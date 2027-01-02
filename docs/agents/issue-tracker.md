# Issue tracker: Notion

Issues (Tasks) and Specs (Docs) for Etkan live in **Notion** inside workspace **`goal 2026`** via the `notion_notion` MCP server. GitHub Issues on `taha-shabaan/etkan` (`#1`–`#13`) have been archived and closed as migrated to Notion.

## Workspace Anchors

- **Project Home:** `https://app.notion.com/p/447d5a66010d81febe5be1af8983fb04` (Page ID: `447d5a66-010d-81fe-be5b-e1af8983fb04`)
- **Tasks Database (`Etkan Tasks`):**
  - Page URL: `https://app.notion.com/p/447d5a66010d8184aafce13e048567eb`
  - Data Source ID: `collection://447d5a66-010d-8197-b49a-000b06cdad5b`
  - Status Board View: `view://447d5a66-010d-8157-a444-000cc33517a8`
- **Docs Database (`Etkan Docs & Decisions`):**
  - Page URL: `https://app.notion.com/p/447d5a66010d816e986bcdb69dca4aa2`
  - Data Source ID: `collection://447d5a66-010d-8144-92c2-000b641e72ff`
  - Master Spec Page: `https://app.notion.com/p/447d5a66010d812182ead2b3398ed113`
- **Business Blueprint:** `https://app.notion.com/p/447d5a66010d81fbb713e44ab5495535`

## Conventions (Notion MCP `notion_notion`)

- **Create a ticket (Task):** `notion-create-pages` with `parent: { type: "data_source_id", data_source_id: "447d5a66-010d-8197-b49a-000b06cdad5b" }`. Set `Task` (title), `Ticket` (`01`..`NN`), `Status` (`Backlog` / `Ready` / `Blocked` / `In Progress` / `Done`), `Triage` (`ready-for-agent`, etc.), `Bounded Context`, `Related Docs`, and `Blocked By` (native self-relation page IDs).
- **Create a spec/doc:** `notion-create-pages` with `parent: { type: "data_source_id", data_source_id: "447d5a66-010d-8144-92c2-000b641e72ff" }`. Set `Document`, `Type`, `Status`, `Owner`.
- **Read a ticket or spec:** `notion-fetch` with the page ID or URL.
- **List / query tickets (Frontier):** `notion-query-data-sources` against `collection://447d5a66-010d-8197-b49a-000b06cdad5b`. A ticket is on the ready frontier when `Status` is `Ready` (or `Backlog`) and every page in `Blocked By` has `Status = "Done"`.
- **Update status / claim / close:** `notion-update-page` (`command: "update_properties"`) to move `Status` to `In Progress` when starting and `Done` (plus checking off acceptance criteria in the page body and appending commit hash notes) when finished. When a blocker moves to `Done`, check its `Blocks` relation and promote unblocked children from `Blocked` to `Ready`.
- **Comment on a ticket:** `notion-create-comment` on the task page ID.

## When a skill says "publish to the issue tracker"

Create a page in `Etkan Docs & Decisions` (for specs) or `Etkan Tasks` (for tickets).

## When a skill says "fetch the relevant ticket"

Look up the ticket by `Ticket` number (`01`–`12`), title, or URL in `Etkan Tasks` and fetch its full body via `notion-fetch`.
