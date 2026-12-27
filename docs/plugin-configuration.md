# Plugin configuration

What the built-in GitHub release step, and the former first-party plugins, accept under
`plugins[].config`.

```yaml
plugins:
  - name: github
    enabled: true
    config:
      owner: your-org
      repo: your-repo
      draft: false
```

The `github` entry runs relicta's built-in step, and relicta validates its block. For any other
plugin, relicta passes the block through verbatim — it is a `map[string]any` on the wire, and the
plugin validates it.

## GitHub (built in)

| key | type | meaning |
|---|---|---|
| `owner` | `string` | Repository owner. Required. |
| `repo` | `string` | Repository name. Required. |
| `token` | `string` | GitHub token; when unset, `GITHUB_TOKEN`, then `GH_TOKEN`. Prefer the environment. |
| `draft` | `bool` | Create the release as a draft. |
| `prerelease` | `bool` | Mark the release as a prerelease. |
| `generate_release_notes` | `bool` | Use GitHub's auto-generated release notes. |
| `assets` | `[]string` | Files or glob patterns to upload, below the working directory. A pattern that matches nothing fails the step. |
| `discussion_category` | `string` | Create a discussion for the release in this category. |
| `local` | `bool` | Also create the release outside CI. By default the step creates it only when `CI` or `GITHUB_ACTIONS` is true; `--github-release` or `RELICTA_GITHUB_RELEASE_LOCAL=true` do the same as `local: true`. |

An entry with a `path` runs that plugin binary instead of the built-in step.

## Former first-party plugins

The plugins below are no longer listed in any registry relicta ships, and no longer maintained.
The tables describe their last released configuration, for installed copies; each plugin's own
repository is authoritative.

### NPM

NPMPluginConfig is the configuration for the npm plugin.

| key | type | meaning |
|---|---|---|
| `registry` | `string` | Registry is the npm registry URL. |
| `tag` | `string` | Tag is the npm dist-tag to use. |
| `access` | `string` | Access is the package access level (public, restricted). |
| `otp` | `string` | OTP is the one-time password for 2FA. |
| `dry_run` | `bool` | DryRun performs a dry-run publish. |
| `package_dir` | `string` | PackageDir is the directory containing package.json. |

### Slack

SlackPluginConfig is the configuration for the Slack plugin.

| key | type | meaning |
|---|---|---|
| `webhook` | `string` | WebhookURL is the Slack webhook URL. |
| `channel` | `string` | Channel is the channel to post to (overrides webhook default). |
| `username` | `string` | Username is the bot username. |
| `icon_emoji` | `string` | IconEmoji is the bot icon emoji. |
| `icon_url` | `string` | IconURL is the bot icon URL. |
| `notify_on_success` | `bool` | NotifyOnSuccess sends notification on successful release. |
| `notify_on_error` | `bool` | NotifyOnError sends notification on failed release. |
| `include_changelog` | `bool` | IncludeChangelog includes changelog in the notification. |
| `mentions` | `[]string` | Mentions is a list of users/groups to mention. |

### Discord

DiscordPluginConfig is the configuration for the Discord plugin.

| key | type | meaning |
|---|---|---|
| `webhook` | `string` | WebhookURL is the Discord webhook URL (https://discord.com/api/webhooks/...). |
| `username` | `string` | Username is the bot username (overrides webhook default). |
| `avatar_url` | `string` | AvatarURL is the bot avatar URL (overrides webhook default). |
| `notify_on_success` | `bool` | NotifyOnSuccess sends notification on successful release. |
| `notify_on_error` | `bool` | NotifyOnError sends notification on failed release. |
| `include_changelog` | `bool` | IncludeChangelog includes changelog in the notification. |
| `mentions` | `[]string` | Mentions is a list of users/roles to mention (format: <@user_id> or <@&role_id>). |
| `thread_id` | `string` | ThreadID posts to a specific thread within the channel (optional). |
| `color` | `int` | Color is the embed color in decimal (default varies by status). |

### GitLab

GitLabPluginConfig is the configuration for the GitLab plugin.

| key | type | meaning |
|---|---|---|
| `base_url` | `string` | BaseURL is the GitLab instance URL (default: https://gitlab.com). |
| `project_id` | `string` | ProjectID is the GitLab project ID or path (e.g., "group/project"). |
| `token` | `string` | Token is the GitLab personal access token (can use environment variable expansion). |
| `name` | `string` | Name is the release name (default: "Release {version}"). |
| `description` | `string` | Description is the release description (uses release notes if empty). |
| `ref` | `string` | Ref is the tag ref for the release. |
| `released_at` | `string` | ReleasedAt is the release date (ISO 8601 format). |
| `milestones` | `[]string` | Milestones is a list of milestones to associate with the release. |
| `assets` | `[]string` | Assets is a list of files to upload as release assets. |
| `asset_links` | list of `{name, url, filepath, link_type}` | AssetLinks is a list of external asset links. |

### Jira

JiraPluginConfig is the configuration for the Jira plugin.

| key | type | meaning |
|---|---|---|
| `base_url` | `string` | BaseURL is the Jira instance URL (e.g., "https://your-domain.atlassian.net"). |
| `username` | `string` | Username is the Jira username (email for Jira Cloud). |
| `token` | `string` | Token is the Jira API token (can use environment variable expansion). |
| `project_key` | `string` | ProjectKey is the Jira project key (e.g., "PROJ"). |
| `issue_pattern` | `string` | IssuePattern is a regex pattern to extract issue keys from commits (default: `[A-Z][A-Z0-9]*-\d+`). |
| `create_version` | `bool` | CreateVersion creates a version in Jira for the release. |
| `release_version` | `bool` | ReleaseVersion marks the version as released. |
| `update_fix_version` | `bool` | UpdateFixVersion adds the version to fix version of linked issues. |
| `transition_issues` | `bool` | TransitionIssues transitions issues to a specified status. |
| `transition_name` | `string` | TransitionName is the name of the transition to apply (e.g., "Done", "Released"). |
| `add_comment` | `bool` | AddComment adds a comment to linked issues. |
| `comment_template` | `string` | CommentTemplate is the comment template (supports {{.Version}}, {{.Repository}}, {{.ReleaseURL}}). |
| `version_prefix` | `string` | VersionPrefix is a prefix for the Jira version name (e.g., "v"). |
| `version_description` | `string` | VersionDescription is a description template for the Jira version. |

#### GitLab asset links

Each entry of `asset_links`:

| key | type | meaning |
|---|---|---|
| `name` | `string` | Display name for the link. |
| `url` | `string` | URL of the asset. |
| `filepath` | `string` | Direct asset path within the release. |
| `link_type` | `string` | One of `other`, `runbook`, `image`, `package`. |
