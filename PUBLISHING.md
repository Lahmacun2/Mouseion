# Publishing checklist

## Logging

Logs are written to `dbs/logging_db.db` (see the README).

- [x] Log each request: time, path, parameters, status and duration. Slow and failed queries are the most useful to see.
- [x] Count the most queried `type` and place values in a separate small SQLite file. `assistant.db` stays read-only.
  - Count only page 1 of successful searches, so paging does not inflate the numbers.
  - The default `type` (such as `Person`) is included.
- [x] IP addresses are not stored.
- [x] Reduce old logs to counts (daily request totals, weekly search totals).

## Load

One search runs one QLever query, and nothing limits how often it is called.

- [x] Add rate limiting and temporary IP bans.
- [ ] Set a timeout on QLever queries.
- [ ] Cap the number of concurrent searches.

Done: each search parameter can only be given once.

## Database access

- [ ] Make sure port 9004 is not reachable from outside. Only the website should be. Anyone who reaches it and guesses the access token can write to the database.

## Legal and content

- [ ] Privacy policy: drafted, fill in the `[...]` placeholders.
- [ ] Legal notice: page exists, fill in the `[...]` placeholders.
- [x] Credit YAGO 4.6 and link its licence (CC BY 4.0).
- [x] Privacy policy section about people in the data.
- [ ] Offer a working way to remove a person that survives a rebuild of the data.
- [ ] Have a lawyer check the handling of sensitive data (Art. 9 GDPR).

## SEO

- [x] Explain on the home page what the site does.
- [ ] Use specific titles, such as "Search people – Mouseion".
- [ ] Add a meta description to each page. For entity pages, use the entity's comment.
- [ ] Link search results to entity pages with real links. Crawlers generally cannot follow the current JavaScript buttons.
- [ ] Add `robots.txt`, a sitemap, canonical links and a favicon.

Entity pages are the main searchable content, but there are a huge number of them and crawlers visiting them all will load QLever. Start with a sitemap of the most connected entities.
