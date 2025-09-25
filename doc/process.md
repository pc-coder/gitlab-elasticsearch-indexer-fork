# GitLab Elasticsearch Indexer development process

## Maintainers

GitLab Elasticsearch Indexer has the following maintainers:

- Dylan Griffith `@DylanGriffith`
- Dmitry Gruzd `@dgruzd`
- Terri Chu `@terrichu`
- John Mason `@johnmason`

This list is defined at https://about.gitlab.com/team/

### How to become a maintainer

GitLab Elasticsearch Indexer follows a maintainership process based on the [smaller project
template](https://about.gitlab.com/handbook/engineering/workflow/code-review/#maintainership-process-for-smaller-projects).

Anyone may nominate themselves as a trainee by opening a tracking issue using the [`gitlab-elasticsearch-indexer` trainee maintainer template](https://gitlab.com/gitlab-com/www-gitlab-com/-/issues/new?issuable_template=trainee-gitlab-elasticsearch-indexer-maintainer&issue[title]=gitlab-elasticsearch-indexer%20Trainee%20Maintainer%3A%20%5BFull%20Name%5D). It's normally a good idea to check with at least one maintainer or your manager before creating the issue, but it's not required.

## Merging and reviewing contributions

Contributions must be reviewed by at least one maintainer. The final merge must
be performed by a maintainer.

## Releases

> **WARNING**: Tags are mirrored on the [security repository](https://gitlab.com/gitlab-org/security/gitlab-elasticsearch-indexer/-/tags) and [dev repository](https://dev.gitlab.org/gitlab/gitlab-elasticsearch-indexer/-/tags).
Deleting tags will not propagate through mirroring. If you need to delete a tag, you must manually remove it from all mirrored repositories.

### Release process

We use [`git-cliff`](https://github.com/orhun/git-cliff) and [`glab`](https://docs.gitlab.com/editor_extensions/gitlab_cli/) to automate our release workflow.
`git-cliff` handles [`CHANGELOG.md`](../CHANGELOG.md) generation and version bumping in the `VERSION` file and `glab` handles creating merge
requests for a release.

#### Automated weekly releases

1. **Scheduled pipeline:** Every week, a [scheduled pipeline](https://gitlab.com/gitlab-org/gitlab-elasticsearch-indexer/-/pipeline_schedules) runs with the `SCHEDULE_TYPE=weekly_release` variable.
2. **Change detection:** The `release_create_mr` job automatically checks if there are changes since the last release:
    - Uses `git-cliff` to determine if conventional commits warrant a version bump
    - Skips release creation if no version bump is detected
3. **Automated release MR:** When changes are detected, the job will:
    * Update the [`VERSION`](../VERSION) file
    * Generate/update the [`CHANGELOG.md`](../CHANGELOG.md) file
    * Create a unique release branch (format: `release_v{version}_{timestamp}_{short_sha}`)
    * Create a merge request with detailed change summary
4. **Manual review:** Maintainers review and merge the automated release MR
5. **Tag creation:** The `version_tag` job automatically tags the new release.
6. **Update indexer version in `gitlab-org/gitlab`:** After the tag is created, [`renovate-gitlab-bot`](https://gitlab.com/gitlab-org/frontend/renovate-gitlab-bot/-/blob/c15f294582549a3700579ce1a1a1094d24504e9d/renovate/gitlab/indexer.config.js)
   will open a merge request to `gitlab-org/gitlab` to update the version reference in [`GITLAB_ELASTICSEARCH_INDEXER_VERSION`](https://gitlab.com/gitlab-org/gitlab/-/blob/master/GITLAB_ELASTICSEARCH_INDEXER_VERSION).

## Versioning

GitLab Elasticsearch Indexer uses a variation of SemVer. We don't use
"normal" SemVer because we have to be able to integrate into GitLab stable
branches.

A version has the format MAJOR.MINOR.PATCH.

- Major and minor releases are tagged on the `main` branch
- If the change is backwards compatible, increment the MINOR counter
- If the change breaks compatibility, increment MAJOR and set MINOR to `0`
- Patch release tags must be made on stable branches
- Only make a patch release when targeting a GitLab stable branch

This means that tags that end in `.0` (e.g. `8.5.0`) must always be on
the main branch, and tags that end in anything other than `.0` (e.g.
`8.5.2`) must always be on a stable branch.

> The reason we do this is that SemVer suggests something like a
> refactoring constitutes a "patch release", while the GitLab stable
> branch quality standards do not allow for back-porting refactorings
> into a stable branch.
