# What Linkz costs to run

**In short:** with up to a few thousand bookmarks, Linkz uses about **10 to 25 MiB of memory** and, while you are not using it, **almost no CPU**: under 0.1 % of one CPU core, so little that a short run can hardly measure it. That holds with the new tab page open, and also with 50,000 bookmarks.

## Results

A GitHub workflow runs the benchmark after every push to `main` and writes the results here, so they come from GitHub's shared Linux machines. Those vary a bit from run to run, and so do the numbers.

<!-- results:start -->
Measured on 2026-12-22 on Intel(R) Xeon(R) Platinum 8370C CPU @ 2.80GHz (4 cores, 16 GiB) with Linux: Linkz from commit `8663bca`, go1.27.5, 25 s idle per file size.

| Bookmarks | File | Memory after start | CPU while idle | Memory after use | CPU for 100 loads + 20 saves |
|---:|---:|---:|---:|---:|---:|
| example | 1 KiB | 14 MiB | 0.0 ms/min (0.0000 %) | 15 MiB | 50 ms |
| 1000 | 316 KiB | 17 MiB | 0.0 ms/min (0.0000 %) | 20 MiB | 250 ms |
| 10000 | 3193 KiB | 39 MiB | 24.0 ms/min (0.0400 %) | 64 MiB | 1340 ms |
| 50000 | 16098 KiB | 120 MiB | 0.0 ms/min (0.0000 %) | 238 MiB | 6190 ms |
<!-- results:end -->

What the columns mean:

- **File:** the size of the linkz file, about 320 bytes per bookmark.
- **Memory after start:** the resident memory (RSS), the part of the computer's memory Linkz really occupies, 2 seconds after the start.
- **CPU while idle:** CPU time used per minute while nobody uses Linkz but a browser has it open, so the page's live-update connection stays open. The percentage is of one CPU core. The program can only count in steps of 10 ms, so with 25 seconds measured, "24 ms/min" means one such step: the real value is at most that.
- **Memory after use:** the resident memory after 100 page loads and 20 new bookmarks. Saving builds the whole file in memory, so this grows with the number of bookmarks. Go hands unused memory back to the system over time; how fast that happens was not measured.
- **CPU for 100 loads + 20 saves:** the CPU time these 120 requests took in total. Divide by 120 for the average per request. With 50,000 bookmarks each save rewrites a 16 MiB file.

## Why Linkz is quiet when idle

While nobody uses it, Linkz only wakes up every 5 seconds to check the modification time of the linkz file and of the config file, so it notices changes made on other computers. It reads a file again only when it has changed. An open browser tab holds one connection that sends nothing until a bookmark changes.

The program itself takes about 13 MB of disk space.

## Measure it yourself

```bash
task bench
```

This builds Linkz and runs [`bench/resources.sh`](bench/resources.sh), which takes about 2 minutes. It needs `curl` and `awk` and works on macOS and Linux. It starts Linkz on port 18888 with a temporary config and generated linkz files, so your own bookmarks and config are not touched. To measure the idle time longer and more exactly, set `IDLE` to the seconds per file size, for example `IDLE=120 task bench`. `task bench:update` writes the results into this file. To measure another build, run `bench/resources.sh path/to/Linkz`.
