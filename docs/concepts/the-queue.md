---
title: The queue
parent: Concepts
nav_order: 2
---

# The queue

lazyaria keeps its own queue. A download waits there until a slot is
free, then starts in queue order. A new download goes to the bottom.

## Change the order

In the [terminal interface](../guides/terminal-interface.md), select a
waiting download and press `T` for the top of the queue, `+` up one,
`-` down one, or `B` for the bottom. The right-click menu has the same
four items. From the command line:

```sh
lazyaria move 14 top
```

`move` takes one or more downloads and a place: `top`, `up`, `down` or
`bottom`. Downloads given together keep their order among themselves.

Only waiting downloads move. A download that is running, finished or
failed is skipped.

A moved download keeps its place after a pause, a resume, a retry, a
refresh, and a restart of the daemon or aria2.

## What takes a slot

`downloads.max_concurrent` is how many downloads may run at once. A
running download takes a slot. A seeding torrent does not. Neither does
a finished download that lazyaria is copying to another drive.

The setting is live. A higher value starts waiting downloads at once. A
lower one stops nothing that is already running: it only keeps the queue
waiting until enough downloads finish.

## Pause and resume

Pause sets a download aside; it takes no slot. Resume puts it back in
line at the place it had, and it starts when a slot is free.

## With an external aria2

With `engine.attach_url`, lazyaria uses an aria2 that someone else
started. lazyaria still keeps its queue, and that aria2's own
`max-concurrent-downloads` applies as well. Unlike
`downloads.max_concurrent`, that limit counts seeding torrents.
