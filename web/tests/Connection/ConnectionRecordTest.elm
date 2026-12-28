module Connection.ConnectionRecordTest exposing (suite)

import Connection.ConnectionRecord as ConnectionRecord exposing (Finding(..), Outcome(..), Record)
import Connection.RecordShape as RecordShape exposing (Entry(..), Load, Run, Tests, aLoad, aRun, at, loadShape, loadsShape, noTests, outcome)
import Expect
import Json.Decode as Decode
import Json.Encode as Encode
import Test exposing (Test, describe, test)
import Time


suite : Test
suite =
    describe "the connection record"
        [ runs, testsDue, testResults, bounds, heldText ]


runs : Test
runs =
    describe "runs of failed checks"
        [ describe "a failed check is counted by how it failed"
            (List.map
                (\( name, kind, ( key, millis ) ) ->
                    test name <|
                        \_ ->
                            answeredPage
                                |> fails kind 0 millis
                                |> holds
                                    { answeredLoad
                                        | entries = [ Failed { aRun | last = at millis, outcomes = [ outcome key 1 millis millis ] } ]
                                    }
                )
                [ ( "a timeout after 10 s", Timeout, ( "timeout", 10000 ) )
                , ( "a network error after 4 ms", NetworkError, ( "network-error", 4 ) )
                , ( "a 5xx after 300 ms", ServerError, ( "5xx", 300 ) )
                ]
            )
        , describe "checks that fail one after another share a run, which makes a test with the second"
            (List.map
                (\( name, kind, outcomes ) ->
                    test name <|
                        \_ ->
                            freshPage
                                |> fails Timeout 0 10000
                                |> fails kind 1000 12000
                                |> holds
                                    { startedLoad
                                        | entries = [ Failed { aRun | last = at 12000, outcomes = outcomes, tests = { noTests | made = 1 } } ]
                                    }
                )
                [ ( "two of one outcome keep the shortest and the longest", Timeout, [ outcome "timeout" 2 10000 11000 ] )
                , ( "two outcomes are counted apart", NetworkError, [ outcome "timeout" 1 10000 10000, outcome "network-error" 1 11000 11000 ] )
                ]
            )
        , test "a run begins with the earliest sent of its failed checks" <|
            \_ ->
                freshPage
                    |> fails NetworkError 1500 1504
                    |> fails Timeout 0 10000
                    |> holds
                        { startedLoad
                            | entries =
                                [ Failed
                                    { aRun
                                        | outcomes = [ outcome "timeout" 1 10000 10000, outcome "network-error" 1 4 4 ]
                                        , tests = { noTests | made = 1 }
                                    }
                                ]
                        }
        , test "the first answer ends the run and is the load's, and a later one moves neither" <|
            \_ ->
                freshPage
                    |> fails Timeout 2000 12000
                    |> answeredAt 13000
                    |> answeredAt 20000
                    |> holds
                        { startedLoad
                            | answered = Just (at 13000)
                            , entries = [ Failed { aRun | first = at 2000, last = at 12000, answered = Just (at 13000) } ]
                        }
        , describe "a failed check after an answer"
            (List.map
                (\( name, sent, entries ) ->
                    test name <|
                        \_ ->
                            freshPage
                                |> fails Timeout 1000 11000
                                |> fails Timeout 2000 12000
                                |> answeredAt 13000
                                |> fails Timeout sent (sent + 10000)
                                |> holds { startedLoad | answered = Just (at 13000), entries = entries }
                )
                [ ( "sent before it is counted in the run the answer ended"
                  , 12999
                  , [ Failed { answeredRun | last = at 22999, outcomes = [ outcome "timeout" 3 10000 10000 ] } ]
                  )
                , ( "sent as it arrived starts a new run"
                  , 13000
                  , [ Failed answeredRun, Failed { aRun | first = at 13000, last = at 23000 } ]
                  )
                ]
            )
        , test "a failed check sent before an answer starts a new run once the page was hidden since" <|
            \_ ->
                freshPage
                    |> fails Timeout 1000 11000
                    |> answeredAt 13000
                    |> happens ConnectionRecord.Hidden 14000
                    |> fails Timeout 12000 22000
                    |> holds
                        { startedLoad
                            | answered = Just (at 13000)
                            , entries =
                                [ Failed { aRun | first = at 1000, last = at 11000, answered = Just (at 13000) }
                                , Hidden (at 14000)
                                , Failed { aRun | first = at 12000, last = at 22000 }
                                ]
                        }
        , describe "hiding, showing and reloading are entries of their own, which end the run"
            (List.map
                (\( name, event, entry ) ->
                    test name <|
                        \_ ->
                            freshPage
                                |> fails Timeout 0 10000
                                |> happens event 300000
                                |> fails Timeout 299000 309000
                                |> holds
                                    { startedLoad
                                        | entries = [ Failed aRun, entry (at 300000), Failed { aRun | first = at 299000, last = at 309000 } ]
                                    }
                )
                [ ( "the page is hidden", ConnectionRecord.Hidden, RecordShape.Hidden )
                , ( "the page is shown", ConnectionRecord.Shown, RecordShape.Shown )
                , ( "the owner presses Reload", ConnectionRecord.Reload, RecordShape.Reload )
                ]
            )
        , test "an answer after the page was hidden leaves the run unanswered" <|
            \_ ->
                freshPage
                    |> fails Timeout 0 10000
                    |> happens ConnectionRecord.Hidden 14000
                    |> answeredAt 20000
                    |> holds { startedLoad | answered = Just (at 20000), entries = [ Failed aRun, RecordShape.Hidden (at 14000) ] }
        , test "1000 answered checks after the first leave the load as it was" <|
            \_ ->
                List.foldl (\n -> answeredAt (1000 + n)) answeredPage (List.range 1 1000)
                    |> holds answeredLoad
        ]


testsDue : Test
testsDue =
    describe "when a run makes a test"
        (List.map
            (\( name, ( setUp, ends ), expected ) ->
                test name <|
                    \_ ->
                        setUp
                            |> ConnectionRecord.failed Timeout { sent = time (ends - 100), ended = time ends }
                            |> (\( record, due ) -> ( due /= Nothing, testsMade record ))
                            |> Expect.equal expected
            )
            [ ( "none with the first failed check after an answer", ( answeredPage, 60000 ), ( False, Just 0 ) )
            , ( "one with the second", ( failingAt [ 50000 ], 60000 ), ( True, Just 1 ) )
            , ( "one 30 s after the last", ( failingAt (nineWithTestAt 30000), 60000 ), ( True, Just 2 ) )
            , ( "none 29.999 s after the last", ( failingAt (nineWithTestAt 30001), 60000 ), ( False, Just 1 ) )
            , ( "none for a run an answer ended, with a second check sent before it", ( failingAt [ 11000 ] |> answeredAt 13000, 12100 ), ( False, Just 0 ) )
            ]
        )


{-| The ends of nine failed checks, the second of which makes the only test.
-}
nineWithTestAt : Int -> List Int
nineWithTestAt made =
    1000 :: made :: List.map (\n -> made + n * 1000) (List.range 1 7)


testResults : Test
testResults =
    describe "what a test adds to its run"
        [ describe "counts what it found"
            (List.map
                (\( name, findings, expected ) ->
                    test name <|
                        \_ ->
                            findAll findings testing
                                |> lastTests
                                |> Expect.equal (Ok expected)
                )
                [ ( "no network, and neither the worker nor the other route answers", [ Offline ], { oneTest | offline = 1 } )
                , ( "the worker answers, and the other route does not", [ WorkerAnswered ], { oneTest | worker = 1 } )
                , ( "the worker and the other route answer"
                  , [ WorkerAnswered, OtherAnswered (time 62000) ]
                  , { oneTest | worker = 1, other = 1, otherFirst = Just (at 62000) }
                  )
                , ( "only the other route answers", [ OtherAnswered (time 62000) ], { oneTest | other = 1, otherFirst = Just (at 62000) } )
                ]
            )
        , test "otherFirst stays the first answer of the other route when a later test is answered too" <|
            \_ ->
                testing
                    |> Tuple.mapFirst (fails Timeout 80000 90000)
                    |> findAll [ OtherAnswered (time 62000), OtherAnswered (time 91000) ]
                    |> lastTests
                    |> Expect.equal (Ok { noTests | made = 2, other = 2, otherFirst = Just (at 62000) })
        , describe "a test that ends after its run counts for nothing"
            (List.map
                (\( name, end ) ->
                    test name <|
                        \_ ->
                            let
                                ended : ( Record, Int )
                                ended =
                                    Tuple.mapFirst end testing
                            in
                            findAll [ Offline, WorkerAnswered, OtherAnswered (time 64000) ] ended
                                |> written
                                |> Expect.equal (written (Tuple.first ended))
                )
                [ ( "a check was answered", answeredAt 63000 )
                , ( "the page was hidden", happens ConnectionRecord.Hidden 63000 )
                , ( "the page was shown", happens ConnectionRecord.Shown 63000 )
                , ( "the owner pressed Reload", happens ConnectionRecord.Reload 63000 )
                , ( "a new run has begun since", happens ConnectionRecord.Hidden 63000 >> fails Timeout 63000 73000 )
                ]
            )
        ]


bounds : Test
bounds =
    describe "what is kept"
        [ describe "the newest 20 entries of a load"
            (List.map
                (\( name, ( held, act ), expected ) ->
                    test name <|
                        \_ ->
                            shownTimes held
                                |> act
                                |> holds { startedLoad | entries = expected }
                )
                [ ( "a 20th entry is kept beside the others"
                  , ( 19, happens ConnectionRecord.Hidden 21000 )
                  , shownEntries 1 19 ++ [ RecordShape.Hidden (at 21000) ]
                  )
                , ( "a 21st drops the oldest"
                  , ( 20, happens ConnectionRecord.Hidden 21000 )
                  , shownEntries 2 20 ++ [ RecordShape.Hidden (at 21000) ]
                  )
                , ( "a failed check as the 21st drops the oldest"
                  , ( 20, fails Timeout 30000 40000 )
                  , shownEntries 2 20 ++ [ Failed { aRun | first = at 30000, last = at 40000 } ]
                  )
                ]
            )
        , test "a test of a run in a full load is counted" <|
            \_ ->
                shownTimes 20
                    |> fails Timeout 49000 59000
                    |> withTest 60000
                    |> findAll [ WorkerAnswered ]
                    |> lastTests
                    |> Expect.equal (Ok { oneTest | worker = 1 })
        , describe "a report takes the loads kept at the start and this one"
            (List.map
                (\( name, held, expected ) ->
                    test name <|
                        \_ ->
                            started "p9" (Just (loadsText (List.map aLoad held)))
                                |> happens ConnectionRecord.Hidden 1000
                                |> ConnectionRecord.report
                                |> RecordShape.shape
                                |> Expect.equal
                                    (loadsShape
                                        (List.map aLoad expected
                                            ++ [ { startedLoad | page = "p9", entries = [ RecordShape.Hidden (at 1000) ] } ]
                                        )
                                    )
                )
                [ ( "as the 8th beside 7", pages 1 7, pages 1 7 )
                , ( "the last 8 of them when 8 were kept", pages 1 8, pages 2 8 )
                ]
            )
        , test "8 loads of 20 runs, each with every outcome and a test, are at most 64 KiB" <|
            \_ ->
                List.foldl (\n held -> Just (reportText (fullLoad n held))) Nothing (List.range 1 8)
                    |> Maybe.withDefault ""
                    |> Expect.all
                        [ Decode.decodeString (Decode.list (Decode.field "entries" (Decode.list Decode.value)))
                            >> Result.map (List.map List.length)
                            >> Expect.equal (Ok (List.repeat 8 20))
                        , String.length >> Expect.atMost 65536
                        ]
        ]


heldText : Test
heldText =
    describe "the kept text"
        [ test "another tab's load stays as it wrote it, and this one goes last" <|
            \_ ->
                started "p1" (Just (loadsText [ otherTab ]))
                    |> ConnectionRecord.report
                    |> RecordShape.shape
                    |> Expect.equal (loadsShape [ otherTab, startedLoad ])
        , describe "what the page cannot use is passed over"
            (List.map
                (\( name, held, kept ) ->
                    test name <|
                        \_ ->
                            started "p9" held
                                |> ConnectionRecord.report
                                |> RecordShape.shape
                                |> Expect.equal (loadsShape (kept ++ [ { startedLoad | page = "p9" } ]))
                )
                [ ( "nothing is held, or storage cannot be read", Nothing, [] )
                , ( "text that is not JSON", Just "not JSON", [] )
                , ( "the JSON object {}", Just "{}", [] )
                , ( "a load whose served is a word of no page", Just (between { startedLoad | served = "x" }), [ aLoad "p1", aLoad "p2" ] )
                , ( "a load whose how is a word of no page", Just (between { startedLoad | how = "x" }), [ aLoad "p1", aLoad "p2" ] )
                ]
            )
        , test "a key the record has no place for is not written again" <|
            \_ ->
                started "p9" (Just """[{"page":"p1","at":1,"how":"navigate","served":"worker","answered":null,"entries":[],"answer":"SECRET"}]""")
                    |> reportText
                    |> String.contains "SECRET"
                    |> Expect.equal False
        ]


{-| Kept text with the given load between p1 and p2.
-}
between : Load -> String
between load =
    loadsText [ aLoad "p1", load, aLoad "p2" ]


{-| A load holding every kind of event and a run of failures with all its keys.
-}
otherTab : Load
otherTab =
    { page = "p2"
    , at = at -30000
    , how = "reload"
    , served = "kept-late"
    , answered = Just (at 500)
    , entries =
        [ RecordShape.Hidden (at 600)
        , RecordShape.Shown (at 700)
        , Failed
            { first = at 800
            , last = at 12000
            , answered = Just (at 13000)
            , outcomes = [ outcome "timeout" 2 10000 10003, outcome "network-error" 1 4 4, outcome "5xx" 1 300 300 ]
            , tests = { made = 1, offline = 1, worker = 1, other = 1, otherFirst = Just (at 12000) }
            }
        , RecordShape.Reload (at 20000)
        ]
    }


time : Int -> Time.Posix
time millis =
    Time.millisToPosix (at millis)


started : String -> Maybe String -> Record
started page kept =
    ConnectionRecord.init page { kept = kept, at = at -60000, how = "navigate", served = "worker" }


freshPage : Record
freshPage =
    started "p1" Nothing


startedLoad : Load
startedLoad =
    aLoad "p1"


answeredPage : Record
answeredPage =
    answeredAt -1000 freshPage


answeredLoad : Load
answeredLoad =
    { startedLoad | answered = Just (at -1000) }


answeredRun : Run
answeredRun =
    { aRun
        | first = at 1000
        , last = at 12000
        , answered = Just (at 13000)
        , outcomes = [ outcome "timeout" 2 10000 10000 ]
        , tests = { noTests | made = 1 }
    }


answeredAt : Int -> Record -> Record
answeredAt millis =
    ConnectionRecord.answered (time millis)


fails : ConnectionRecord.Outcome -> Int -> Int -> Record -> Record
fails kind sent ended =
    ConnectionRecord.failed kind { sent = time sent, ended = time ended } >> Tuple.first


happens : ConnectionRecord.Event -> Int -> Record -> Record
happens event millis =
    ConnectionRecord.happened event (time millis)


{-| A page whose checks, each taking 100 ms, failed at these times.
-}
failingAt : List Int -> Record
failingAt =
    List.foldl (\ended -> fails Timeout (ended - 100) ended) answeredPage


{-| A further failed check, and the run it says to test; -1 when it says none.
-}
withTest : Int -> Record -> ( Record, Int )
withTest ended =
    ConnectionRecord.failed Timeout { sent = time (ended - 10000), ended = time ended }
        >> Tuple.mapSecond (Maybe.withDefault -1)


{-| A page whose open run has made one test at 14:01:00.
-}
testing : ( Record, Int )
testing =
    freshPage
        |> fails Timeout 49000 59000
        |> withTest 60000


oneTest : Tests
oneTest =
    { noTests | made = 1 }


findAll : List Finding -> ( Record, Int ) -> Record
findAll findings ( record, run ) =
    List.foldl (ConnectionRecord.tested run) record findings


written : Record -> Result String RecordShape.Shape
written =
    ConnectionRecord.load >> RecordShape.shape


holds : Load -> Record -> Expect.Expectation
holds load record =
    written record |> Expect.equal (loadShape load)


{-| The tests of the load's newest run.
-}
lastTests : Record -> Result String Tests
lastTests record =
    let
        tests : Decode.Decoder Tests
        tests =
            Decode.map5 Tests
                (Decode.field "made" Decode.int)
                (Decode.field "offline" Decode.int)
                (Decode.field "worker" Decode.int)
                (Decode.field "other" Decode.int)
                (Decode.field "otherFirst" (Decode.nullable Decode.int))
    in
    ConnectionRecord.load record
        |> Decode.decodeValue (Decode.field "entries" (Decode.list (Decode.maybe (Decode.at [ "failed", "tests" ] tests))))
        |> Result.mapError Decode.errorToString
        |> Result.andThen
            (List.filterMap identity
                >> List.reverse
                >> List.head
                >> Result.fromMaybe "the load holds no run"
            )


testsMade : Record -> Maybe Int
testsMade =
    lastTests >> Result.toMaybe >> Maybe.map .made


{-| A page shown so many times, once at each whole second from 14:00:01.
-}
shownTimes : Int -> Record
shownTimes count =
    List.foldl (\n -> happens ConnectionRecord.Shown (n * 1000)) freshPage (List.range 1 count)


shownEntries : Int -> Int -> List Entry
shownEntries from to =
    List.map (\n -> RecordShape.Shown (at (n * 1000))) (List.range from to)


pages : Int -> Int -> List String
pages from to =
    List.map (\n -> "p" ++ String.fromInt n) (List.range from to)


loadsText : List Load -> String
loadsText =
    Encode.list RecordShape.encodeLoad >> Encode.encode 0


reportText : Record -> String
reportText =
    ConnectionRecord.report >> Encode.encode 0


{-| A load of 20 runs, each with a timeout, a network error, a 5xx, a test that
found everything, and an answer.
-}
fullLoad : Int -> Maybe String -> Record
fullLoad n kept =
    List.foldl fullRun (started ("page-0123456789-0123456789-0123456" ++ String.fromInt n) kept) (List.range 0 19)


fullRun : Int -> Record -> Record
fullRun n record =
    let
        from : Int
        from =
            n * 100000
    in
    record
        |> fails Timeout from (from + 10000)
        |> withTest (from + 11000)
        |> findAll [ Offline, WorkerAnswered, OtherAnswered (time (from + 12000)) ]
        |> fails NetworkError (from + 100) (from + 12445)
        |> fails ServerError (from + 15000) (from + 27345)
        |> answeredAt (from + 30000)
