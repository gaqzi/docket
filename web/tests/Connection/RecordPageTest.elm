module Connection.RecordPageTest exposing (suite)

import Browser.Events
import Connection.ConnectionRecord as ConnectionRecord exposing (Finding(..))
import Connection.RecordShape as RecordShape exposing (Entry(..), Load, aLoad, aRun, at, loadShape, loadsShape, noTests, outcome)
import Connection.SnapshotReads as SnapshotReads
import Expect
import Fixtures
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.Flags as Flags
import Main
import Page.Page as Page
import Reports.Reporter as Reporter
import State.Changes.UnsentReports as UnsentReports
import Test exposing (Test, describe, test)
import TestPage exposing (apply, flags)
import Time


suite : Test
suite =
    describe "the page's connection record"
        [ theStart, theTidying, checks, events, tests, shellAnswers, keptOut, reports, pagesWithNone ]


theStart : Test
theStart =
    describe "a page writes its load as it starts"
        (List.map
            (\view ->
                test ("on " ++ view) <|
                    \_ ->
                        ConnectionRecord.connectionRecordWriteAtStart (flagsKeeping Nothing view Nothing)
                            |> Maybe.map RecordShape.shape
                            |> Expect.equal (Just (loadShape startedLoad))
            )
            [ "board", "work", "backlog" ]
        )


theTidying : Test
theTidying =
    test "a page has the kept text tidied as it starts: from the text it was given, an unusable load between p1 and p2, to p1, p2 and its own load" <|
        \_ ->
            let
                kept : Maybe String
                kept =
                    Just (Encode.encode 0 (Encode.list RecordShape.encodeLoad [ aLoad "p1", { startedLoad | page = "bad", served = "x" }, aLoad "p2" ]))
            in
            ConnectionRecord.connectionRecordTidyAtStart (flagsKeeping Nothing "board" kept)
                |> Maybe.map (\tidy -> ( tidy.was, RecordShape.textShape tidy.tidied ))
                |> Expect.equal (Just ( kept, loadsShape [ aLoad "p1", aLoad "p2", startedLoad ] ))


checks : Test
checks =
    describe "a timed check"
        [ describe "that did not reach docket is a failed run"
            (List.map
                (\( name, reply, key ) ->
                    test name <|
                        \_ ->
                            writtenFor (checked 0 300 reply) TestPage.fresh
                                |> Expect.equal
                                    (Just
                                        (loadShape
                                            { startedLoad
                                                | entries = [ Failed { aRun | last = at 300, outcomes = [ outcome key 1 300 300 ] } ]
                                            }
                                        )
                                    )
                )
                [ ( "a timeout", failed Http.Timeout, "timeout" )
                , ( "a network error", failed Http.NetworkError, "network-error" )
                , ( "a status 500", failed (Http.BadStatus 500), "5xx" )
                , ( "a 502 that names the page served", SnapshotReads.PageServed "build-2" (failed (Http.BadStatus 502)), "5xx" )
                ]
            )
        , describe "that ends any other way is the load's answer"
            (List.map
                (\( name, reply ) ->
                    test name <|
                        \_ ->
                            writtenFor (checked 0 300 reply) TestPage.fresh
                                |> Expect.equal (Just (loadShape { startedLoad | answered = Just (at 300) }))
                )
                [ ( "a board", boardLoaded )
                , ( "changes to the board", SnapshotReads.BoardChanged Nothing Fixtures.board )
                , ( "no change", SnapshotReads.BoardUnchanged )
                , ( "a status 499", failed (Http.BadStatus 499) )
                , ( "a body that cannot be read", failed (Http.BadBody "not a board") )
                ]
            )
        , test "answered after the first writes nothing" <|
            \_ ->
                apply [ checked 0 300 SnapshotReads.BoardUnchanged ] TestPage.fresh
                    |> writtenFor (checked 1500 1800 SnapshotReads.BoardUnchanged)
                    |> Expect.equal Nothing
        , describe "does to the page what its reply does"
            (List.map
                (\( name, replies ) ->
                    test name <|
                        \_ ->
                            apply (List.map (checked 0 300) replies) TestPage.fresh
                                |> pageAndHistory
                                |> Expect.equal (pageAndHistory (apply (List.map Page.SnapshotReadsMsg replies) TestPage.fresh))
                )
                [ ( "a board", [ boardLoaded ] )
                , ( "two failures, which say there is no connection", [ failed Http.NetworkError, failed Http.Timeout ] )
                , ( "a reply that names a newer page", [ SnapshotReads.PageServed "build-2" boardLoaded ] )
                ]
            )
        ]


events : Test
events =
    describe "hiding, showing and reloading"
        [ describe "are written at once, from what the shell saw of the browser's event"
            (List.map
                (\( name, event, entry ) ->
                    test name <|
                        \_ ->
                            writtenFor (happened event 5000) TestPage.fresh
                                |> Expect.equal (Just (loadShape { startedLoad | entries = [ entry (at 5000) ] }))
                )
                [ ( "hidden", ConnectionRecord.Hidden, RecordShape.Hidden )
                , ( "shown", ConnectionRecord.Shown, RecordShape.Shown )
                , ( "reload", ConnectionRecord.Reload, RecordShape.Reload )
                ]
            )
        , describe "are not written by the page's own handling of them"
            (List.map
                (\( name, msg ) ->
                    test name <|
                        \_ ->
                            writtenFor msg TestPage.fresh
                                |> Expect.equal Nothing
                )
                [ ( "the page is hidden", Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged Browser.Events.Hidden) )
                , ( "the page is shown", Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged Browser.Events.Visible) )
                , ( "Reload is pressed", Page.ReloadPressed )
                ]
            )
        ]


tests : Test
tests =
    describe "a test"
        [ test "is made for the run with its second failed check, and not its first" <|
            \_ ->
                ( Main.connectionRecordTestFor TestPage.fresh firstFailure /= Nothing
                , Main.connectionRecordTestFor (apply [ firstFailure ] TestPage.fresh) secondFailure /= Nothing
                )
                    |> Expect.equal ( False, True )
        , test "writes what it found to the run it was made for" <|
            \_ ->
                writtenFor (Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested testedRun WorkerAnswered)) failingPage
                    |> Expect.equal
                        (Just
                            (loadShape
                                { startedLoad
                                    | entries =
                                        [ Failed
                                            { aRun
                                                | last = at 12000
                                                , outcomes = [ outcome "timeout" 2 10000 11000 ]
                                                , tests = { noTests | made = 1, worker = 1 }
                                            }
                                        ]
                                }
                            )
                        )
        , describe "changes nothing on the page, asks docket nothing and makes no further test"
            (List.map
                (\( name, finding ) ->
                    test name <|
                        \_ ->
                            let
                                msg : Page.Msg
                                msg =
                                    Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested testedRun finding)
                            in
                            ( pageAndHistory (apply [ msg ] failingPage)
                            , Main.requestsFor failingPage msg
                            , Main.connectionRecordTestFor failingPage msg
                            )
                                |> Expect.equal ( pageAndHistory failingPage, [], Nothing )
                )
                [ ( "no network", Offline )
                , ( "the worker answered", WorkerAnswered )
                , ( "the other route answered", OtherAnswered (Time.millisToPosix (at 13000)) )
                ]
            )
        ]


shellAnswers : Test
shellAnswers =
    describe "what the shell sends"
        [ describe "of a test is read as its finding"
            (List.map
                (\( name, json, expected ) ->
                    test name <|
                        \_ ->
                            Decode.decodeString Decode.value json
                                |> Result.map TestPage.connectionTestedMsg
                                |> Expect.equal (Ok expected)
                )
                [ ( "no network", """{"run":3,"offline":true}""", Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested 3 Offline) )
                , ( "the worker's sign of life", """{"run":3,"worker":true}""", Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested 3 WorkerAnswered) )
                , ( "the other route's answer and its time", """{"run":3,"other":1798207202000,"status":200}""", Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested 3 (OtherAnswered (Time.millisToPosix 1798207202000))) )
                , ( "the other route's answer of status 499", """{"run":3,"other":1798207202000,"status":499}""", Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested 3 (OtherAnswered (Time.millisToPosix 1798207202000))) )
                , ( "the other route's answer of status 500, which is none", """{"run":3,"other":1798207202000,"status":500}""", Page.NoOp )
                , ( "the other route's answer without a status, which is none", """{"run":3,"other":1798207202000}""", Page.NoOp )
                , ( "anything else", """{"surprise":1}""", Page.NoOp )
                ]
            )
        , describe "of the page being hidden, shown or reloaded is read as that event"
            (List.map
                (\( name, json, expected ) ->
                    test name <|
                        \_ ->
                            Decode.decodeString Decode.value json
                                |> Result.map TestPage.pageEventSeenMsg
                                |> Expect.equal (Ok expected)
                )
                [ ( "hidden"
                  , """{"event":"hidden","at":1798207202000}"""
                  , Page.ConnectionRecordMsg (ConnectionRecord.PageEventSeen { event = ConnectionRecord.Hidden, at = Time.millisToPosix 1798207202000 })
                  )
                , ( "shown"
                  , """{"event":"shown","at":1798207202000}"""
                  , Page.ConnectionRecordMsg (ConnectionRecord.PageEventSeen { event = ConnectionRecord.Shown, at = Time.millisToPosix 1798207202000 })
                  )
                , ( "reload"
                  , """{"event":"reload","at":1798207202000}"""
                  , Page.ConnectionRecordMsg (ConnectionRecord.PageEventSeen { event = ConnectionRecord.Reload, at = Time.millisToPosix 1798207202000 })
                  )
                , ( "an event of another name", """{"event":"focus","at":1798207202000}""", Page.NoOp )
                , ( "anything else", """{"surprise":1}""", Page.NoOp )
                ]
            )
        ]


keptOut : Test
keptOut =
    describe "the record stays out of"
        [ describe "the history"
            (List.map
                (\( name, msg ) ->
                    test name <|
                        \_ ->
                            apply [ msg ] failingPage
                                |> Page.messages
                                |> Expect.equal (Page.messages failingPage)
                )
                [ ( "a page event the shell saw", happened ConnectionRecord.Hidden 20000 )
                , ( "a test's finding", Page.ConnectionRecordMsg (ConnectionRecord.ConnectionTested testedRun WorkerAnswered) )
                ]
            )
        , test "the model a report carries" <|
            \_ ->
                pageHolding "page-1" [ aLoad "kept-page" ]
                    |> apply [ firstFailure, happened ConnectionRecord.Hidden 20000 ]
                    |> Page.encodeModel
                    |> Encode.encode 0
                    |> (\text -> ( String.contains "kept-page" text, String.contains "\"entries\"" text ))
                    |> Expect.equal ( False, False )
        ]


reports : Test
reports =
    describe "a report's page"
        [ test "holds, in both forms, the loads kept at the start and then this one as it is" <|
            \_ ->
                pageHolding "page-1" [ aLoad "p1", aLoad "p2" ]
                    |> apply [ happened ConnectionRecord.Hidden 5000 ]
                    |> filing "stuck again"
                    |> records
                    |> Expect.equal
                        (Ok
                            (bothForms
                                [ aLoad "p1", aLoad "p2", { startedLoad | entries = [ RecordShape.Hidden (at 5000) ] } ]
                            )
                        )
        , test "sent by a later page keeps the record from when it was filed" <|
            \_ ->
                pageHolding "page-1" []
                    |> filing "stuck again"
                    |> storedPages
                    |> Result.map
                        (\( page, refPage ) ->
                            let
                                later : Page.Model
                                later =
                                    pageHolding "page-2" [ { startedLoad | entries = [ RecordShape.Reload (at 5000) ] } ]
                                        |> apply [ listed "stuck again" ]
                            in
                            TestPage.reportUploadFor later (read page refPage)
                                |> Maybe.map (.page >> recordOf)
                        )
                    |> Expect.equal (Ok (Just (Ok (loadsShape [ startedLoad ]))))
        , test "filed again after Put back holds the record of now" <|
            \_ ->
                pageHolding "page-1" []
                    |> filing "too big"
                    |> storedPages
                    |> Result.andThen
                        (\( page, refPage ) ->
                            pageHolding "page-2" [ startedLoad ]
                                |> apply
                                    [ listed "too big"
                                    , read page refPage
                                    , Page.ReporterMsg (Reporter.ReportReplied "page-1:r1" (UnsentReports.Refused "no"))
                                    , Page.ReporterMsg (Reporter.ReportPutBack "page-1:r1")
                                    , read page refPage
                                    ]
                                |> records
                        )
                    |> Expect.equal (Ok (bothForms [ startedLoad, aLoad "page-2" ]))
        ]


pagesWithNone : Test
pagesWithNone =
    describe "a page showing a report or the style guide keeps no record"
        (List.map
            (\( name, start, opened ) ->
                describe name
                    [ test "writes and tidies nothing as it starts" <|
                        \_ ->
                            ( ConnectionRecord.connectionRecordWriteAtStart start |> Maybe.map (Encode.encode 0)
                            , ConnectionRecord.connectionRecordTidyAtStart start
                            )
                                |> Expect.equal ( Nothing, Nothing )
                    , test "writes nothing and makes no test as checks fail and it is hidden" <|
                        \_ ->
                            let
                                page : Page.Model
                                page =
                                    Main.init start |> Tuple.first |> apply opened

                                failing : Page.Model
                                failing =
                                    apply [ firstFailure ] page
                            in
                            ( [ writtenFor firstFailure page
                              , writtenFor (happened ConnectionRecord.Hidden 5000) page
                              ]
                            , Main.connectionRecordTestFor failing secondFailure
                            )
                                |> Expect.equal ( [ Nothing, Nothing ], Nothing )
                    ]
            )
            [ ( "before the report has loaded", flagsKeeping (Just "r1") "board" (Just keptText), [] )
            , ( "once the report is restored", flagsKeeping (Just "r1") "board" (Just keptText), [ Page.ReportLoaded filedReport ] )
            , ( "as the style guide", flagsKeeping Nothing "style-guide" (Just keptText), [] )
            ]
            ++ [ test "a report filed from a restored report holds no connection, neither its own nor the report's" <|
                    \_ ->
                        Main.init (flagsKeeping (Just "r1") "board" (Just keptText))
                            |> Tuple.first
                            |> apply [ Page.ReportLoaded filedReport ]
                            |> filing "still stuck"
                            |> storedPages
                            |> Result.map (\( page, refPage ) -> List.map hasRecord [ page, refPage ])
                            |> Expect.equal (Ok [ False, False ])
               ]
        )


flagsKeeping : Maybe String -> String -> Maybe String -> Flags.Flags
flagsKeeping report view kept =
    let
        start : { kept : Maybe String, at : Int, how : String, served : String }
        start =
            TestPage.connection
    in
    { flags | page = "page-1", report = report, view = view, connection = { start | kept = kept, at = at -60000 } }


{-| A page on the Threads section with this id, started when these
loads were kept.
-}
pageHolding : String -> List Load -> Page.Model
pageHolding page kept =
    let
        start : Flags.Flags
        start =
            flagsKeeping Nothing "board" (Just (Encode.encode 0 (Encode.list RecordShape.encodeLoad kept)))
    in
    Main.init { start | page = page } |> Tuple.first


startedLoad : Load
startedLoad =
    aLoad "page-1"


keptText : String
keptText =
    Encode.encode 0 (Encode.list RecordShape.encodeLoad [ aLoad "p1" ])


{-| The record of a report that r1's page filed, as a restoring page reads it.
-}
filedReport : Result String Page.Report
filedReport =
    TestPage.filedPage { x = 0, y = 0 } (pageHolding "r1-page" [ aLoad "r1-kept" ])
        |> Decode.decodeValue Page.reportDecoder
        |> Result.mapError Decode.errorToString


checked : Int -> Int -> SnapshotReads.Msg -> Page.Msg
checked sent ended reply =
    Page.SnapshotReadsMsg (SnapshotReads.CheckTimed { sent = Time.millisToPosix (at sent), ended = Time.millisToPosix (at ended) } reply)


failed : Http.Error -> SnapshotReads.Msg
failed error =
    SnapshotReads.BoardLoaded Nothing (Err error)


boardLoaded : SnapshotReads.Msg
boardLoaded =
    SnapshotReads.BoardLoaded Nothing (Ok Fixtures.board)


happened : ConnectionRecord.Event -> Int -> Page.Msg
happened event millis =
    Page.ConnectionRecordMsg (ConnectionRecord.PageEventSeen { event = event, at = Time.millisToPosix (at millis) })


firstFailure : Page.Msg
firstFailure =
    checked 0 10000 (failed Http.Timeout)


secondFailure : Page.Msg
secondFailure =
    checked 1000 12000 (failed Http.Timeout)


{-| A page whose open run has two failed checks, and so one test.
-}
failingPage : Page.Model
failingPage =
    apply [ firstFailure, secondFailure ] TestPage.fresh


{-| The run failingPage's test was made for; -1 when it made none.
-}
testedRun : Int
testedRun =
    Main.connectionRecordTestFor (apply [ firstFailure ] TestPage.fresh) secondFailure
        |> Maybe.withDefault -1


writtenFor : Page.Msg -> Page.Model -> Maybe (Result String RecordShape.Shape)
writtenFor msg model =
    Main.connectionRecordWriteFor model msg |> Maybe.map RecordShape.shape


{-| What the model encodes, the view's state among it, and the history. The
record is in neither.
-}
pageAndHistory : Page.Model -> ( String, List String )
pageAndHistory model =
    ( Encode.encode 0 (Page.encodeModel model), Page.messages model )


filing : String -> Page.Model -> Page.Model
filing text =
    apply [ Page.ReporterMsg Reporter.ReportOpened, Page.ReporterMsg (Reporter.ReportTyped text) ]


{-| The whole and the by-reference page that filing what the box holds would store.
-}
storedPages : Page.Model -> Result String ( String, String )
storedPages model =
    TestPage.reportStoreFor model (Page.ReporterMsg (Reporter.ReportScrolled { x = 0, y = 0 }))
        |> List.head
        |> Maybe.map
            (Decode.decodeValue
                (Decode.field "put" (Decode.map2 Tuple.pair (Decode.field "page" Decode.string) (Decode.field "refPage" Decode.string)))
                >> Result.mapError Decode.errorToString
            )
        |> Maybe.withDefault (Err "nothing was stored")


recordOf : String -> Result String (Result String RecordShape.Shape)
recordOf page =
    Decode.decodeString (Decode.field "connection" Decode.value) page
        |> Result.map RecordShape.shape
        |> Result.mapError (\_ -> "the page holds no connection")


records : Page.Model -> Result String (List (Result String RecordShape.Shape))
records model =
    storedPages model
        |> Result.andThen (\( page, refPage ) -> Result.map2 (\whole reference -> [ whole, reference ]) (recordOf page) (recordOf refPage))


bothForms : List Load -> List (Result String RecordShape.Shape)
bothForms loads =
    List.repeat 2 (loadsShape loads)


hasRecord : String -> Bool
hasRecord page =
    Decode.decodeString (Decode.field "connection" Decode.value) page
        |> Result.toMaybe
        |> (/=) Nothing


listed : String -> Page.Msg
listed text =
    Page.ReporterMsg (Reporter.ReportsListed [ { id = "page-1:r1", text = text, files = [] } ])


read : String -> String -> Page.Msg
read page refPage =
    Page.ReporterMsg (Reporter.ReportRead "page-1:r1" (UnsentReports.Found { page = page, refPage = Just refPage, files = [] }))
