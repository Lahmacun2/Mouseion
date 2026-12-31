# wikifacts

Explores YAGO 4.6 data and provides a website, "Mouseion", to search people, events, creative works, places and organizations without writing SPARQL.

- **QLever** (`localhost:9004`) holds the graph and answers all searches.
- **SQLite** (`dbs/assistant.db`) supports the web forms with suggestions and type lists.

## Folders

| Path | Content | In Git |
|---|---|---|
| [`website/`](website/) | Go web app | yes |
| [`recreate_db_scripts/`](recreate_db_scripts/) | Rebuild both databases | yes |
| [`exploratory_scripts/`](exploratory_scripts/) | Data analysis helpers | yes, without `*.csv` |
| [`context_markdowns/`](context_markdowns/) | Notes, predicate list, class hierarchies | no |
| [`samples/`](samples/) | Small excerpts of the YAGO files and schema | yes |
| `ontology_db/` | QLever data and index | `Qleverfile` only |
| `dbs/` | SQLite databases: `assistant.db` and the log `logging_db.db` | no |
| `tmp/` | Temporary files | no |

## Recreate the data

Needs `qlever` 0.7.0, `sqlite3`, `python3`, `curl` and `unzip`, and at least 30 GB of free disk space. The `Qleverfile` allows QLever up to 30 GB of RAM for queries; lower `MEMORY_FOR_QUERIES` on a smaller machine. Stop the website first. **This drops and recreates the SQLite tables**, and downloads data and Python packages if missing.

```bash
bash recreate_db_scripts/reproduce.sh
```

It downloads YAGO, creates the event, person, place and creative work type triples, indexes, starts QLever, builds SQLite, adds the other two sets of triples below and re-indexes once. With an existing index, missing type triples are added and indexed first. The last steps build the SQLite hierarchy tables and count the values per page kind.

- Indexing is skipped if an index exists. `--reindex` forces it.
- A set of triples is skipped if its zip file is in `ontology_db/`. Delete the zip to recreate it.
- If the final re-index fails, run again with `--reindex`.

| Added triples | Script | Zip in `ontology_db/` |
|---|---|---|
| `rdf:type`: a more specific type for events typed only as `Event` | `add_types.py event` | `yago-4.6-event-types.zip` |
| `rdf:type`: a more specific type for people typed only as `Person` | `add_types.py person` | `yago-4.6-person-types.zip` |
| `rdf:type`: a more specific type for places typed only as `Place` | `add_types.py place` | `yago-4.6-place-types.zip` |
| `rdf:type`: a more specific type for works typed only as `CreativeWork` | `add_types.py work` | `yago-4.6-work-types.zip` |
| `yago:is_inside`: every place a place lies in, including itself | `add_is_inside.py` | `yago-4.6-is-inside.zip` |
| `yago:connectionCount`: how connected an entity is | `add_connection_count.py` | `yago-4.6-connection-count.zip` |

After re-indexing by hand, always restart the server (`qlever stop && qlever start`). A server left running fails with `ZSTD error`.

| Other files in `recreate_db_scripts/` | Purpose |
|---|---|
| `reproduce.sh` | Runs the rebuild |
| `create_value_db.py` | Builds SQLite; `--types-only` only updates the `type` flags |
| `add_kind_counts.py` | Adds `amount_person`, `amount_event`, ... to the value tables; run after `create_value_db.py`, needs `is_inside` in the index |
| `create_indexes.sql` | SQLite autocomplete indexes |
| `create_hierarchy_db.py` | Builds `type_parent`, `place` and `place_parent` for the broader/narrower buttons; adds missing parent types with `amount = 0` |
| `top_events.txt` | Event and type per line, assigned from names and descriptions; delete the zip after editing |
| `event_type_iris.txt` | IRI of each type used in `top_events.txt` |
| `only_person_additions.txt` | Person, comment and type per line, assigned from comments and other facts; delete the zip after editing |
| `person_type_iris.txt` | IRI of each type used in `only_person_additions.txt` |
| `only_place_additions.txt` | Place, comment and type per line, assigned from comments and names; delete the zip after editing |
| `place_type_iris.txt` | IRI of each type used in `only_place_additions.txt` |
| `only_work_additions.txt` | Creative work, comment and type per line, assigned from comments, library shelfmarks, ISBNs and page counts; delete the zip after editing |
| `work_type_iris.txt` | IRI of each type used in `only_work_additions.txt` |
| `connection_count_predicates.txt` | Predicates counted by `connectionCount`, one per line |
| `suppressed_event_type_iris.txt` | Event types whose `connectionCount` is halved |

### Connection count

For each person, event, creative work, organization and place: the number of different predicates on its outgoing links plus the number of different predicates on its incoming links, using the predicates in `connection_count_predicates.txt`. 100 incoming `partOf` links count as 1. Self-links are not counted. Unconnected entities get `0`. The count is halved (rounded down) for entities with at least one type in `suppressed_event_type_iris.txt`: the classes under "Sports and games", "Festivals and celebrations" and "Event formats" in the full event hierarchy.

`add_connection_count.py --preview NAME` shows the count for an entity without writing anything. After editing the list or the script, delete the zip and run `reproduce.sh`.

## Run the website

Needs Go 1.22 or newer and a C compiler.

```bash
cd ontology_db && qlever start
cd ../website && go run .
```

Open http://localhost:8080. Run from inside `website/`, or set the paths with `-db`, `-logdb`, `-qlever` and `-addr`.

### Logs

The website writes to `dbs/logging_db.db`. It is created only if it does not exist, with `value` filled from the types and places in `assistant.db`. An existing file is kept; values not in `value` are logged as `other`. No IP addresses are stored; times are UTC. When the website starts and then once a week, past days of `request` are summarised.

| Table or view | Content |
|---|---|
| `request` | Every request except static files: time, method, path, parameters, status, duration. Raw rows of past days are summarised into `daily` and deleted |
| `daily`, `daily_counts` | Requests and failed requests (status 400 or higher) per day and path, kept permanently |
| `person`, `event`, `creative_work`, `place`, `organization` | Searched types and places of the current week, one row each (`field_id`, `value_id`), from page 1 of successful searches. Summarised into `value_popularity` and emptied when a new week starts (Monday, UTC) |
| `value_popularity`, `popular_values` | Count per week, field and value across all pages, kept permanently |
| `path`, `field`, `value` | Names referenced by id from the tables above |

`path` and `field` are filled at startup from `logPaths` and `logFields` in `logging.go`; any other path is logged as `other`. Add new routes and logged fields to those lists.

```bash
sqlite3 dbs/logging_db.db 'SELECT * FROM popular_values LIMIT 20'
```

Templates and static files are built into the program, so restart it after changing them.

## Website

| URL | Purpose |
|---|---|
| `/` | Home page: introduction, how to search, about the data |
| `/legalnotice`, `/privacypolicy` | Legal pages |
| `/person`, `/events`, `/works`, `/places`, `/organizations` | Person, event, creative work, place and organization search |
| `/entity?iri=…` | All triples of one entity, as subject and as object |
| `/person-hierarchy`, `/event-hierarchy`, `/creative-work-hierarchy`, `/place-hierarchy`, `/organization-hierarchy` | Types used more than 100 times, grouped into categories |
| `/person-hierarchy-full`, `/event-hierarchy-full`, `/creative-work-hierarchy-full`, `/place-hierarchy-full`, `/organization-hierarchy-full` | All types |

| API | Returns |
|---|---|
| `/api/person?birthPlace=Germany&sort=importance` | 20 people per page with their English comments, and whether there are more |
| `/api/events?location=Germany&startDate_from=1900` | 20 events per page with their English comments, and whether there are more |
| `/api/works?creator=Pablo+Picasso` | 20 creative works per page with their English comments, and whether there are more |
| `/api/places?location=Germany` | 20 places per page with their English comments, and whether there are more |
| `/api/organizations?location=Germany` | 20 organizations per page with their English comments, and whether there are more |
| `/api/suggest?field=birthPlace&q=Ger` | Up to 10 suggestions, most frequent first |
| `/api/random?field=birthPlace` | A random value |
| `/api/related?field=type&value=Writer` | Up to 3 direct parents and 10 direct subclasses (or places), most used first; for `type` and the place fields |
| `/api/range?field=type&from=90` | 20 values from a point between rarest (0) and most common (100) |

Each search is one QLever query. The search endpoints take `page`, starting at 1, and accept each parameter only once. The pages have "previous" and "next" buttons; no total is counted.

`suggest`, `random` and `range` use the Person fields; add `kind=events` for the Event fields and `kind=works`, `kind=places` or `kind=organizations` for those pages.

| File in `website/` | Content |
|---|---|
| `main.go` | Server and routes |
| `related.go` | Broader and narrower suggestions |
| `ratelimit.go` | Rate limit and temporary IP bans per client, and `robots.txt`; limits are the constants at the top |
| `templates/legalnotice.html`, `templates/privacypolicy.html` | Legal pages; fill in the `[...]` placeholders before publishing |
| `logging.go` | Request and search logging |
| `static.go` | Static files, their cache headers and page templates |
| `*_test.go`, `testdata/` | Tests, see below |
| `kinds.go` | What differs between the five search pages |
| `form.go` | Fields of the five search forms and their grouping |
| `person.go` | Query builder and search handler for all topics |
| `suggest.go`, `random.go`, `range.go` | Autocomplete, randomize and slider options, including their limits |
| `entity.go` | Single entity page |
| `hierarchy.go`, `categories.go` | Hierarchy pages and their categories |
| `prefixes.go` | Prefixes and the prefix of each predicate |
| `api.go` | QLever request and JSON response helpers |
| `templates/`, `static/` | HTML, jQuery 3.7.1 and Terminal CSS 0.7.4 (dark, phosphor green on black); the search pages share `search.html` |
| `static/backdrop/*.txt` | ASCII art shown once behind each page, from the top left; `backdrop.js` picks the file by address |

### How a search works

- All filled fields must match. Values are English labels and capitals matter, e.g. `Male (gender)`.
- `familyName`, `givenName` and `sportNumber` are matched as plain text.
- `birthDate`, `deathDate`, `floruit`, `startDate` and `endDate` take a year range. BC years are negative.
- Each search is limited to its class (`schema:Person`, `schema:Event`, `schema:CreativeWork`, `schema:Place`, `schema:Organization`) and its subclasses. A chosen `type` includes its subclasses.
- `birthPlace`, `deathPlace`, `burialPlace`, `location` and `locationCreated` also match places inside the given one.
- Sorting by importance uses `connectionCount`. The other option, "Alphabetical", orders by IRI.
- Autocomplete needs two characters and matches the start of a value.
- Except for `type`, suggestions are not limited to values used by that topic.

The hierarchy pages are built once when the website starts. Restart it after changing the data. Their sections are collapsed, and not every browser opens them when searching with Ctrl+F.

The "get options" thresholds and row counts in `range.go` are fixed, chosen to give about 1,000 values per field. Update them when the database changes.

### Tests

With QLever running and `dbs/assistant.db` present:

```bash
cd website && go test -v
```

The 50 cases in `testdata/person_cases.json` compare the person search with hand-written SPARQL. `tmp/update_people_cases.py` recalculates the expected results for the same inputs, and `tmp/gen_people_cases.py` creates new cases. Run both from the project root. Where more than 20 people match, the test only checks that the first page has 20 and that all of them match.

`pages_test.go` covers every page, the search and helper APIs of all five topics, the entity page and static files. `logging_test.go` covers search counting, the weekly rollover and the daily summary on temporary databases.

## Data

**QLever:** YAGO 4.6 facts, beyond-Wikipedia facts, taxonomy and schema, plus the added triples above. Configured in `ontology_db/Qleverfile`.

**SQLite:**

- One table per predicate: `value`, `label`, `amount` (how often it occurs).
- `table_navigation`: `name`, `prefix`, `kind` (`entity`, `text`, `year`), `table_name`.
- The `type` table also has `is_person`, `is_event`, `is_creative_work`, `is_organization`, `is_place`.

## Exploratory scripts

Run them from inside `exploratory_scripts/`, using `wikienv/bin/python`.

| Script | Purpose |
|---|---|
| `label_predicates.py`, `export_chosen_predicates.py` | Choose predicates and export the list |
| `predicate_examples.py`, `pred_subject_types.py` | Examples and subject types per predicate |
| `type_objects.py`, `distinct_predicates.py` | List type values and predicates |
| `draw_hierarchy.py` | Interactive HTML tree of a class |
| `add_value_numerical.py` | Optional integer year column in SQLite |
| `edit_head.py` | Shortens the prefixes in `yago-facts.ttl` |

## TODOS
- Redo the borders for the sliders on the websites later, after adding new types to all type classes.
