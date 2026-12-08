# GitHub Discussions operations

This recipe gives the GitHub API calls for a suggestions backlog (E7) kept in GitHub Discussions. The skill that links here decides when each operation is allowed; this file only says how to perform it. The skills that use it carry identical copies.

`gh` has no `discussion` command, so every call goes through `gh api`. Replace `OWNER`, `REPO`, and the other capitalized values. Pass text with `-f`, and a body longer than one line from a file with `-F body=@FILE`.

## Permissions

| Operation | Classic token scope | Fine-grained repository permission |
| --- | --- | --- |
| Reading: availability, categories, search, read-back, resolving a URL | none for a public repository; `repo` for a private one | Discussions: read; Metadata: read |
| Searching issues | none for a public repository; `repo` for a private one | Issues: read |
| Creating a discussion, commenting, replying | `public_repo` for a public repository; `repo` for a private one | Discussions: read and write |
| Labeling, unlabeling, closing, or reopening a discussion | `public_repo` for a public repository; `repo` for a private one | Discussions: read and write |

A call refused for lack of permission is a routing failure, not a reason to ask for a broader token.

## Never

No skill changes a category or a repository setting, or creates a label. No skill calls `deleteDiscussion`, `deleteDiscussionComment`, `updateDiscussion`, `updateDiscussionComment`, or `markDiscussionCommentAsAnswer`: an entry is never rewritten or removed, and a correction is a new comment.

## Check availability and list the categories

```sh
gh api graphql -f owner=OWNER -f name=REPO -f query='
query($owner: String!, $name: String!) {
  repository(owner: $owner, name: $name) {
    id
    hasDiscussionsEnabled
    discussionCategories(first: 25) { nodes { id slug name } }
  }
}'
```

Discussions is available when `hasDiscussionsEnabled` is `true`. A configured category exists when its `name` in `.garage/config.yaml` equals a returned `slug`. Keep the repository `id` and the chosen category's `id` for creating a discussion. A repository has at most 25 categories, so one page lists them all.

## Search for duplicates and related topics

Discussions, open and closed:

```sh
gh api graphql -f q='repo:OWNER/REPO KEY TERMS' -f query='
query($q: String!) {
  search(type: DISCUSSION, query: $q, first: 20) {
    nodes { ... on Discussion { number title url closed locked category { slug } } }
  }
}'
```

Issues, open and closed:

```sh
gh search issues --repo OWNER/REPO "KEY TERMS"
```

Results come from every category in the repository; each discussion's `category { slug }` shows which. GitHub returns only results that contain every term, so a long query misses matches. Search with one or two core terms at a time, and repeat with variants: other word forms, synonyms, and the name of the affected endpoint, command, or file. Open each candidate to judge whether it covers the same observation; a title alone can mislead.

## Create a discussion

```sh
gh api graphql -f repo=REPOSITORY_ID -f cat=CATEGORY_ID -f title='TITLE' -F body=@BODY_FILE -f query='
mutation($repo: ID!, $cat: ID!, $title: String!, $body: String!) {
  createDiscussion(input: {repositoryId: $repo, categoryId: $cat, title: $title, body: $body}) {
    discussion { id number url }
  }
}'
```

The response's `url` is the entry's URL.

## Comment on a discussion, or reply to a comment

Find the discussion's id, and whether it can take a comment:

```sh
gh api graphql -f owner=OWNER -f name=REPO -F number=NUMBER -f query='
query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    discussion(number: $number) { id url closed locked }
  }
}'
```

A locked discussion takes no comment. Then comment:

```sh
gh api graphql -f id=DISCUSSION_ID -F body=@BODY_FILE -f query='
mutation($id: ID!, $body: String!) {
  addDiscussionComment(input: {discussionId: $id, body: $body}) { comment { id url } }
}'
```

To reply, add `-f reply=COMMENT_ID`, declare `$reply: ID!`, and pass `replyToId: $reply`. A reply goes under a top-level comment, never under another reply. The response's `url` is the comment's or reply's URL.

## Read an entry back

```sh
gh api graphql -f id=NODE_ID -f query='
query($id: ID!) {
  node(id: $id) {
    ... on Discussion { url title body category { slug } }
    ... on DiscussionComment { url body discussion { url category { slug } } }
  }
}'
```

Use the `id` that the create or comment call returned. The entry is verified when the call succeeds and returns the URL, the category, and the body that were written. A comment's category is its discussion's.

## Resolve a discussion, comment, or reply URL

A discussion URL has the form `https://github.com/OWNER/REPO/discussions/NUMBER`. A comment or reply URL adds `#discussioncomment-DATABASE_ID`. Read the discussion and find the matching `databaseId`:

```sh
gh api graphql -f owner=OWNER -f name=REPO -F number=NUMBER -f query='
query($owner: String!, $name: String!, $number: Int!) {
  repository(owner: $owner, name: $name) {
    discussion(number: $number) {
      id url title body closed category { slug }
      comments(first: 100) {
        nodes {
          id databaseId url body
          replies(first: 100) { nodes { id databaseId url body } }
        }
      }
    }
  }
}'
```

A discussion with more comments, or a comment with more replies, needs further pages: add `pageInfo { hasNextPage endCursor }` and pass `after:` with the cursor.

## Discussion lifecycle

A discussion's label and native state reflect the disposition recorded in it, and only after that disposition is recorded. The linking skill's "Suggestion dispositions (E7)" section says who decides a disposition, and when a closed discussion is reopened.

| Disposition | Label | Native state |
| --- | --- | --- |
| Recorded | None | Open |
| Promoted | The disposition's label | Open while the governing work is outstanding |
| Deferred | The disposition's label | Open |
| Resolved | The disposition's label | Closed: `RESOLVED` |
| Declined | The disposition's label | Closed: `OUTDATED` |
| Superseded by another discussion | The disposition's label | Closed: `DUPLICATE` |
| Superseded by an issue or another durable record | The disposition's label | Closed: `OUTDATED` |

The disposition's label is the label the project already uses for that disposition, if it has one. Without one, the discussion gets no label. Leave every other label, such as a classification label, in place.

**Several observations in one discussion.** Each observation's disposition is recorded in a reply to that observation's comment.

- **Open or closed.** The discussion stays open while any observation is *Recorded*, *Promoted*, or *Deferred*.
- **Label.** It gets a disposition label only when every observation has the same disposition.
- **Close reason.** When every observation is *Resolved*, *Declined*, or *Superseded*, but they differ, close it with:
  1. `RESOLVED`, if any observation is *Resolved*;
  2. otherwise `DUPLICATE`, if every observation is *Superseded* by another discussion;
  3. otherwise `OUTDATED`.

  Such a discussion gets no disposition label. Each observation's own disposition comment stays authoritative.

**Order.** For each recorded disposition:

1. post the disposition comment;
2. add the new label, and remove the label of any disposition it replaces;
3. close or reopen the discussion;
4. read the discussion back, and confirm its comment, labels, and state.

## Label a discussion

Labels only reflect a recorded disposition. Find an existing label; never create one:

```sh
gh api graphql -f owner=OWNER -f name=REPO -f q='LABEL NAME' -f query='
query($owner: String!, $name: String!, $q: String!) {
  repository(owner: $owner, name: $name) { labels(first: 20, query: $q) { nodes { id name } } }
}'
```

```sh
gh api graphql -f id=DISCUSSION_ID -f label=LABEL_ID -f query='
mutation($id: ID!, $label: ID!) {
  addLabelsToLabelable(input: {labelableId: $id, labelIds: [$label]}) { clientMutationId }
}'
```

To remove the label of a disposition that a later recorded disposition replaces:

```sh
gh api graphql -f id=DISCUSSION_ID -f label=LABEL_ID -f query='
mutation($id: ID!, $label: ID!) {
  removeLabelsFromLabelable(input: {labelableId: $id, labelIds: [$label]}) { clientMutationId }
}'
```

## Close a discussion

Closing only reflects a recorded disposition. GitHub's reasons are `RESOLVED`, `OUTDATED`, and `DUPLICATE`, and none of them is a disposition. [Discussion lifecycle](#discussion-lifecycle) gives the reason for each:

```sh
gh api graphql -f id=DISCUSSION_ID -f reason=RESOLVED -f query='
mutation($id: ID!, $reason: DiscussionCloseReason!) {
  closeDiscussion(input: {discussionId: $id, reason: $reason}) { discussion { url closed } }
}'
```

## Reopen a discussion

Reopening only reflects an explicit Workflow Owner decision, recorded in the discussion:

```sh
gh api graphql -f id=DISCUSSION_ID -f query='
mutation($id: ID!) {
  reopenDiscussion(input: {discussionId: $id}) { discussion { url closed } }
}'
```
