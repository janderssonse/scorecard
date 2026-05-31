// Copyright 2026 OpenSSF Scorecard Authors
//
// Licensed under the Apache License, Version 2.0 (the "License");
// you may not use this file except in compliance with the License.
// You may obtain a copy of the License at
//
//      http://www.apache.org/licenses/LICENSE-2.0
//
// Unless required by applicable law or agreed to in writing, software
// distributed under the License is distributed on an "AS IS" BASIS,
// WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
// See the License for the specific language governing permissions and
// limitations under the License.

package forgejorepo

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/ossf/scorecard/v5/clients"
)

type forgejoBranch struct {
	Name                          string   `json:"name"`
	Protected                     bool     `json:"protected"`
	RequiredApprovals             int32    `json:"required_approvals"`
	EnableStatusCheck             bool     `json:"enable_status_check"`
	StatusCheckContexts           []string `json:"status_check_contexts"`
	EffectiveBranchProtectionName string   `json:"effective_branch_protection_name"`
}

type forgejoBranchProtection struct {
	RuleName              string   `json:"rule_name"`
	BranchName            string   `json:"branch_name"`
	ApplyToAdmins         bool     `json:"apply_to_admins"`
	BlockOnOutdatedBranch bool     `json:"block_on_outdated_branch"`
	DismissStaleApprovals bool     `json:"dismiss_stale_approvals"`
	EnablePush            bool     `json:"enable_push"`
	EnablePushWhitelist   bool     `json:"enable_push_whitelist"`
	EnableStatusCheck     bool     `json:"enable_status_check"`
	RequiredApprovals     int32    `json:"required_approvals"`
	StatusCheckContexts   []string `json:"status_check_contexts"`
}

func (c *Client) isArchived() (bool, error) {
	if err := c.requireHEAD("IsArchived"); err != nil {
		return false, err
	}
	info, err := c.getRepoInfo()
	if err != nil {
		return false, err
	}
	return info.Archived, nil
}

func (c *Client) getBranch(branch string) (*clients.BranchRef, error) {
	if err := c.requireHEAD("GetBranch"); err != nil {
		return nil, err
	}

	var apiBranch forgejoBranch
	if err := c.getJSON(c.repoAPIPath("branches/"+url.PathEscape(branch)), nil, &apiBranch); err != nil {
		return nil, fmt.Errorf("Forgejo GetBranch: %w", err)
	}

	branchRef := c.branchRefFrom(apiBranch)
	protectionName := apiBranch.EffectiveBranchProtectionName
	if protectionName == "" {
		protectionName = apiBranch.Name
	}
	if apiBranch.Protected && protectionName != "" {
		if protection, err := c.getBranchProtection(protectionName); err != nil {
			return nil, err
		} else if protection != nil {
			applyBranchProtection(branchRef, *protection)
		}
	}
	return branchRef, nil
}

func (c *Client) getCreatedAt() (time.Time, error) {
	info, err := c.getRepoInfo()
	if err != nil {
		return time.Time{}, err
	}
	return info.CreatedAt, nil
}

func (c *Client) getDefaultBranchName() (string, error) {
	if info, err := c.getRepoInfo(); err == nil && info.DefaultBranch != "" {
		return info.DefaultBranch, nil
	}

	branch, err := c.git.GetDefaultBranchName()
	if err != nil {
		return "", err
	}
	return strings.TrimPrefix(branch, "refs/heads/"), nil
}

func (c *Client) getDefaultBranch() (*clients.BranchRef, error) {
	if err := c.requireHEAD("GetDefaultBranch"); err != nil {
		return nil, err
	}

	branch, err := c.getDefaultBranchName()
	if err != nil {
		return nil, err
	}
	return c.getBranch(branch)
}

func (c *Client) getRepoInfo() (forgejoRepoInfo, error) {
	c.repoInfoOnce.Do(func() {
		if err := c.getJSON(c.repoAPIPath(""), nil, &c.repoInfo); err != nil {
			c.repoInfoErr = fmt.Errorf("Forgejo repo metadata: %w", err)
		}
	})
	return c.repoInfo, c.repoInfoErr
}

func (c *Client) requireHEAD(method string) error {
	if c.commitSHA == "" || strings.EqualFold(c.commitSHA, clients.HeadSHA) {
		return nil
	}
	return fmt.Errorf("%w: %s only supported for HEAD queries", clients.ErrUnsupportedFeature, method)
}

func (c *Client) getBranchProtection(name string) (*forgejoBranchProtection, error) {
	var protection forgejoBranchProtection
	if err := c.getJSON(c.repoAPIPath("branch_protections/"+url.PathEscape(name)), nil, &protection); err != nil {
		var httpErr forgejoHTTPError
		if errors.As(err, &httpErr) && (httpErr.status == http.StatusForbidden ||
			httpErr.status == http.StatusUnauthorized || httpErr.status == http.StatusNotFound) {
			return nil, nil
		}
		return nil, fmt.Errorf("Forgejo GetBranchProtection: %w", err)
	}
	return &protection, nil
}

func (c *Client) branchRefFrom(branch forgejoBranch) *clients.BranchRef {
	name := branch.Name
	protected := branch.Protected
	branchRef := &clients.BranchRef{
		Name:      &name,
		Protected: &protected,
	}
	if !branch.Protected {
		return branchRef
	}

	allow := false
	requiredPRs := branch.RequiredApprovals > 0
	requiresStatusChecks := branch.EnableStatusCheck
	branchRef.BranchProtectionRule = clients.BranchProtectionRule{
		AllowDeletions:   &allow,
		AllowForcePushes: &allow,
		PullRequestRule: clients.PullRequestRule{
			Required:                     &requiredPRs,
			RequiredApprovingReviewCount: &branch.RequiredApprovals,
		},
		CheckRules: clients.StatusChecksRule{
			RequiresStatusChecks: &requiresStatusChecks,
			Contexts:             branch.StatusCheckContexts,
		},
	}
	return branchRef
}

func applyBranchProtection(branchRef *clients.BranchRef, protection forgejoBranchProtection) {
	if branchRef == nil {
		return
	}

	protected := true
	allow := false
	// Forgejo exposes direct-push controls separately from review counts; if
	// direct pushes are disabled, changes must flow through pull requests.
	requiredPRs := !protection.EnablePush && !protection.EnablePushWhitelist
	branchRef.Protected = &protected
	branchRef.BranchProtectionRule.AllowDeletions = &allow
	branchRef.BranchProtectionRule.AllowForcePushes = &allow
	branchRef.BranchProtectionRule.EnforceAdmins = &protection.ApplyToAdmins
	branchRef.BranchProtectionRule.PullRequestRule.Required = &requiredPRs
	branchRef.BranchProtectionRule.PullRequestRule.RequiredApprovingReviewCount = &protection.RequiredApprovals
	branchRef.BranchProtectionRule.PullRequestRule.DismissStaleReviews = &protection.DismissStaleApprovals
	branchRef.BranchProtectionRule.CheckRules.UpToDateBeforeMerge = &protection.BlockOnOutdatedBranch
	branchRef.BranchProtectionRule.CheckRules.RequiresStatusChecks = &protection.EnableStatusCheck
	branchRef.BranchProtectionRule.CheckRules.Contexts = protection.StatusCheckContexts
}
