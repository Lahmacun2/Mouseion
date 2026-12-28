# Publishing checklist

## Logging

Logs are written to `assistant_db/logging_db.db` (see the README).

- [x] Log each request: time, path, parameters, status and duration. Slow and failed queries are the most useful to see.
- [x] Count the most queried `type` and place values in a separate small SQLite file. `assistant.db` stays read-only.
  - Count only page 1 of successful searches, so paging does not inflate the numbers.
  - The default `type` (such as `Person`) is included.
- [x] IP addresses are not stored.
- [x] Delete old logs (after 2 months, checked weekly).

## Load

One search runs up to three QLever queries, and nothing limits how often it is called.

- [ ] Add rate limiting.
- [ ] Set a timeout on QLever queries.
- [ ] Cap the number of concurrent searches.

Done: each search parameter can only be given once.

## Database access

- [ ] Make sure port 9004 is not reachable from outside. Only the website should be. Anyone who reaches it and guesses the access token can write to the database.

## Legal and content

- [ ] Privacy notice.
- [ ] Legal notice (*legalnotice*), if required in your country, as in Germany. The planned About page could hold both.
- [ ] Credit YAGO and link its licence (a Creative Commons one; check the terms for 4.6).
- [ ] The data includes living people and may be wrong. Say where it comes from and give a contact for corrections.

## SEO

- [ ] Replace "hello world" on the home page with an explanation of what the site does.
- [ ] Use specific titles, such as "Search people – WikiFacts".
- [ ] Add a meta description to each page. For entity pages, use the entity's comment.
- [ ] Link search results to entity pages with real links. Crawlers generally cannot follow the current JavaScript buttons.
- [ ] Add `robots.txt`, a sitemap, canonical links and a favicon.

Entity pages are the main searchable content, but there are a huge number of them and crawlers visiting them all will load QLever. Start with a sitemap of the most connected entities.
