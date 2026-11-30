---
title: "Survives crashes and restarts."
---

Your job list lives in a database, so nothing you asked for is lost when a process stops. If aria2 crashes, the daemon starts it again and hands back the unfinished downloads. If the daemon itself stops, the next command starts a new one that picks them up.
