The networks of the self-taught bot (internal/bot/learned.go), one per kind of
decision: declare, bury, call and play. "ff learn" writes them, together with
curve.json, the tests it made while learning.

They only fit the inputs of internal/bot/features.go they were trained on. After
a change there, train again:

    go run ./cmd/ff learn -time 15m
    go run ./cmd/ff learn -mix -from internal/bot/nets -time 30m -rate 0.0008 -share 0.3 -every 3

The first run learns among players of the tuned rules, the second goes on among
the characters. To compare new networks with the ones in use, write them to
another folder with -out and run:

    go run ./cmd/ff compare -nets FOLDER new learned
