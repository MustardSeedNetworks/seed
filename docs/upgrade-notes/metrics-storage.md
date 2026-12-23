**Every install:** Seed now stores raw interface, IP SLA and link measurements in about a tenth of the space.

- Raw measurements from before the update (up to 7 days) are no longer shown. Charts and reports use the hourly summaries for that time. The Free edition keeps no summaries, so its charts start empty.
- Seed removes the old rows over the next 7 days and reuses their space, so the database file keeps its size. To shrink it, stop Seed and run `seed compact-database`. That needs enough free disk space for the smaller copy, and changes nothing if there is too little.
