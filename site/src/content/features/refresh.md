---
title: "Refresh an expired link."
---

When a download link expires halfway, `lazyaria refresh` gives the job a new link and keeps the part it already has. Copy a fresh link from the page and pass it with the job number, as in `lazyaria refresh 7 'https://example.com/movie.mkv?sig=new'`. The download starts again from where it stopped, whether the job was running, paused or failed.
