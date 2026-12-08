---
title: Torrents
parent: Guides
nav_order: 6
---

# Torrents

A torrent downloads like any other job, from a magnet link or a
`.torrent` file. This page covers the parts that are different: seeding
limits, the peer and tracker views, and the order of the pieces.

## Seeding limits

A finished torrent can seed, or keep uploading, before it counts as
done. lazyaria stops seeding at whichever comes first: a share ratio or
a number of minutes. `bt.seed_ratio` and `bt.seed_minutes` are the
defaults for new torrents. Both start at `0`; minutes `0` means no
seeding.

Set the limits for one torrent in the terminal interface with `s`, or
from the command line:

```sh
lazyaria seed --ratio 1.5 --minutes 60 14
```

Give one flag to change one limit, or both to change both. Minutes `0`
stops seeding. A change on a running torrent applies at once. It briefly
reconnects the torrent's peers, and a torrent that was checked against
its files re-checks them.

## Peers and trackers

The details of a torrent have three views: info, peers and trackers.
Press `v` to switch between them. Peers show while the torrent runs; a
torrent that is not running has none. The trackers view lists the
torrent's trackers, and whether DHT is on or off. aria2 reports no
status for each tracker, so the list has no per-tracker state.

## First and last pieces first

For a video, the first and last pieces can be fetched before the rest,
so a player can open the file while it downloads. In the terminal
interface, select a torrent that is still downloading and press `f` to
turn this on or off. From the command line:

```sh
lazyaria first-last 14 on
```

`bt.first_last_pieces` turns it on for new torrents. A change briefly
reconnects the torrent's peers, and the part already downloaded is kept.
