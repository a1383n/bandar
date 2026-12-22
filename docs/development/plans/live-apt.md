# Live APT compatibility

Run the real APT client against Ubuntu and Debian through Bandar with isolated
state and distribution keyrings. Assert a second download is served from Bandar.
Revalidate a moving updates pocket, record authenticated generation changes,
and distinguish unchanged metadata from an observed rollover. Keep live network
access opt-in and record results in STATUS.md.

## Results

The default test suite and the opt-in signed local APT tests passed. The live
Ubuntu and Debian smoke checks passed with an alternate Debian origin after
the default CDN stalled. Neither live updates pocket changed during the smoke
run. The local rollover fixture reproduced a signed Release and index change,
and the live test can require an observed rollover with a longer polling window.
