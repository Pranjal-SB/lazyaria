---
title: "Exit codes, JSON and standard input."
---

`lazyaria add --wait` returns when every link it added has finished, with exit code 0 for success and 1 for a failure. Give `-` instead of a link and `add` picks the links out of standard input, so a text file or a web page works. `list`, `status` and `doctor` take `--json`, and `lazyaria doctor` checks the setup and prints a fix for each problem.
