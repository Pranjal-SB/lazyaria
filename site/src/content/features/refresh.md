---
title: "Refresh an expired link."
---

When a download link expires halfway, `lazyaria refresh` gives the job a new link and keeps the part it already has. Copy a fresh link from the page and pass it with the job number, as in `lazyaria refresh 7 'https://example.com/movie.mkv?sig=new'`. A running or failed job starts again from where it stopped, and a paused one stays paused until you resume it.
