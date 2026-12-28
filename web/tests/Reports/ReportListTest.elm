module Reports.ReportListTest exposing (suite)

import Backlog.BacklogSection as BacklogSection
import Connection.SnapshotReads as SnapshotReads
import Expect
import Fixtures exposing (emptyBoard)
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page as Page
import Page.PageKeys as PageKeys
import Reports.Reporter as Reporter
import Sessions.Removing as Removing
import Sessions.StartForm as StartForm
import State.Snapshot as Snapshot
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, id, tag)
import TestPage exposing (apply, fresh, update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataState)
import Threads.Threads as Threads
import Time


suite : Test
suite =
    describe "the reports list"
        [ button
        , openAndClose
        , escape
        , groups
        , lines
        , beads
        , following
        , saved
        ]


button : Test
button =
    describe "the Reports button"
        [ test "stands right after Report, with no key" <|
            \_ ->
                viewing fresh
                    |> Query.find [ dataPiece "bar" ]
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 4 >> Query.has [ id "report-button" ]
                        , Query.index 5 >> Query.has [ dataPiece "reports-button" ]
                        , Query.index 5 >> Query.hasNot [ dataPiece "keycap" ]
                        ]
        , describe "counts the reports not reviewed"
            (List.map
                (\( name, reports, want ) ->
                    test name <|
                        \_ ->
                            listPage reports []
                                |> viewing
                                |> buttonReads want
                )
                [ ( "with no report it reads Reports", [], "Reports" )
                , ( "with every report in a bead it reads Reports", [ built ], "Reports" )
                , ( "with one unhandled report it counts 1", [ missed ], "Reports (1)" )
                , ( "with two unhandled and one in a bead it counts 2", [ wanted, missed, built ], "Reports (2)" )
                ]
            )
        , describe "shows its count on every tab"
            (List.map
                (\tab ->
                    test ("on the tab " ++ tab) <|
                        \_ ->
                            listPage [ missed ] []
                                |> update (Page.TabOpened tab)
                                |> viewing
                                |> buttonReads "Reports (1)"
                )
                [ "board", "work", "backlog", "feed" ]
            )
        , test "pressing it produces ReportListToggled" <|
            \_ ->
                viewing fresh
                    |> Query.find [ dataPiece "reports-button" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ReporterMsg Reporter.ReportListToggled)
        , test "a report not sent yet is neither counted nor listed" <|
            \_ ->
                listPage [] []
                    |> update (Page.ReporterMsg (Reporter.ReportsListed [ { id = "page-0:r1", text = "not sent", files = [] } ]))
                    |> update (Page.ReporterMsg Reporter.ReportListToggled)
                    |> viewing
                    |> Expect.all
                        [ buttonReads "Reports"
                        , list >> Query.has [ exactText "No open reports" ]
                        , list >> Query.findAll [ dataPart "report" ] >> Query.count (Expect.equal 0)
                        ]
        ]


openAndClose : Test
openAndClose =
    describe "opening and closing"
        [ describe "the list is drawn only while open"
            (List.map
                (\( name, msgs, want ) ->
                    test name <|
                        \_ ->
                            apply msgs (listPage [ missed ] [])
                                |> viewing
                                |> Query.findAll [ dataPiece "reports-list" ]
                                |> Query.count (Expect.equal want)
                )
                [ ( "it is closed at first", [], 0 )
                , ( "the button opens it", [ Page.ReporterMsg Reporter.ReportListToggled ], 1 )
                , ( "the button again closes it", [ Page.ReporterMsg Reporter.ReportListToggled, Page.ReporterMsg Reporter.ReportListToggled ], 0 )
                , ( "Close closes it", [ Page.ReporterMsg Reporter.ReportListToggled, Page.ReporterMsg Reporter.ReportListClosed ], 0 )
                ]
            )
        , test "pressing Close produces ReportListClosed" <|
            \_ ->
                opened [ missed ] []
                    |> viewing
                    |> list
                    |> Query.find [ dataPart "close" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ReporterMsg Reporter.ReportListClosed)
        ]


escape : Test
escape =
    describe "Escape"
        [ test "closes the list when nothing else is open" <|
            \_ ->
                opened [] []
                    |> update Page.EscapePressed
                    |> .reporter
                    |> .reportList
                    |> Expect.equal False
        , describe "closes what else is open first, and the list at the next press"
            (List.map
                (\( name, msgs, isOpen ) ->
                    test name <|
                        \_ ->
                            let
                                before : Page.Model
                                before =
                                    apply msgs (opened [] [])

                                once : Page.Model
                                once =
                                    update Page.EscapePressed before

                                twice : Page.Model
                                twice =
                                    update Page.EscapePressed once
                            in
                            [ isOpen before, before.reporter.reportList, isOpen once, once.reporter.reportList, twice.reporter.reportList ]
                                |> Expect.equal [ True, True, False, True, False ]
                )
                [ ( "the priority choices", [ Page.TabOpened "backlog", Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-1" }) ], .backlogSection >> .choosing >> (/=) Nothing )
                , ( "the key list", [ Page.KeyListMsg KeyList.KeyListToggled ], .keyList )
                , ( "a bead's panel", [ Page.ModalsMsg (Modals.BeadOpened "dk-abc1" "") ], .modals >> .bead >> (/=) Nothing )
                , ( "the start form", [ Page.StartFormMsg StartForm.StartOpened ], .start >> .form >> .shown )
                , ( "the report box", [ Page.ReporterMsg Reporter.ReportOpened ], .reporter >> .reporter >> (/=) Nothing )
                , ( "a file's panel", [ Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing) ], .modals >> .file >> (/=) Nothing )
                , ( "the question about removing a session", [ TestPage.boardLoaded Fixtures.board, Page.RemovingMsg (Removing.RemovePressed "s1") ], .removing >> (/=) Nothing )
                ]
            )
        , test "while an answer field has the cursor it sends nothing, so the list stays" <|
            \_ ->
                fresh
                    |> update (TestPage.boardLoaded Fixtures.board)
                    |> update (Page.ThreadsMsg (Threads.FieldFocused "c1"))
                    |> update (Page.ReporterMsg Reporter.ReportListToggled)
                    |> (\model -> Decode.decodeValue (PageKeys.keyDecoder model) escapeInField)
                    |> Result.toMaybe
                    |> Expect.equal Nothing
        ]


groups : Test
groups =
    describe "the groups"
        [ test "the unhandled stand above those in a bead, each under a heading with its count" <|
            \_ ->
                opened [ built, missed, wanted ] []
                    |> viewing
                    |> list
                    |> Query.findAll [ dataPart "group" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ dataState "unhandled" ]
                        , Query.index 0 >> Query.find [ dataPart "heading" ] >> Query.has [ exactText "Not handled yet (2)" ]
                        , Query.index 0 >> idsRead [ "r62", "r60" ]
                        , Query.index 1 >> Query.has [ dataState "in-bead" ]
                        , Query.index 1 >> Query.find [ dataPart "heading" ] >> Query.has [ exactText "In a bead (1)" ]
                        , Query.index 1 >> idsRead [ "r56" ]
                        ]
        , test "each is newest first by report number, one with no time included, and two in one bead are two lines" <|
            \_ ->
                opened
                    [ """{"id":"r9","at":1798275600000,"text":"nine"}"""
                    , """{"id":"r100","at":1798282800000,"text":"hundred"}"""
                    , """{"id":"r2","bead":"dk-abc1"}"""
                    , """{"id":"r10","at":1798279200000,"text":"ten"}"""
                    , """{"id":"r30","at":1798192800000,"text":"thirty","bead":"dk-abc1"}"""
                    , """{"id":"r4","at":1798106400000,"text":"four","bead":"dk-abc1"}"""
                    ]
                    []
                    |> viewing
                    |> list
                    |> Query.findAll [ dataPart "group" ]
                    |> Expect.all
                        [ Query.index 0 >> idsRead [ "r100", "r10", "r9" ]
                        , Query.index 1 >> idsRead [ "r30", "r4", "r2" ]
                        ]
        , describe "a group with no report is left out"
            (List.map
                (\( name, report, want ) ->
                    test name <|
                        \_ ->
                            opened [ report ] []
                                |> viewing
                                |> list
                                |> Query.findAll [ dataPart "group" ]
                                |> Expect.all
                                    [ Query.count (Expect.equal 1)
                                    , Query.index 0 >> Query.has [ dataState want ]
                                    ]
                )
                [ ( "with none in a bead", missed, "unhandled" )
                , ( "with none unhandled", built, "in-bead" )
                ]
            )
        , test "with no report the list says so and has no group" <|
            \_ ->
                opened [] []
                    |> viewing
                    |> list
                    |> Expect.all
                        [ Query.has [ exactText "No open reports" ]
                        , Query.findAll [ dataPart "group" ] >> Query.count (Expect.equal 0)
                        ]
        ]


lines : Test
lines =
    describe "a line"
        [ test "of an unhandled report reads its id, time and text" <|
            \_ ->
                opened [ wanted ] []
                    |> viewing
                    |> line
                    |> Expect.all
                        [ partReads "id" "r62"
                        , partReads "at" "14:43"
                        , partReads "text" "We need a log of events"
                        , Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 0)
                        ]
        , test "of a report in a bead reads also the bead's id, title and state" <|
            \_ ->
                opened [ built ] [ renameBead ]
                    |> viewing
                    |> line
                    |> Expect.all
                        [ partReads "id" "r56"
                        , partReads "at" "25 Dec 10:17"
                        , partReads "text" "Rename the sessions"
                        , partReads "bead" "dk-abc1"
                        , partReads "title" "Rename a session from the page"
                        , partReads "status" "open"
                        ]
        , describe "shows the time in the page's zone"
            (List.map
                (\( name, offset, ( now, at, want ) ) ->
                    test name <|
                        \_ ->
                            opened [ """{"id":"r1","at":""" ++ String.fromInt at ++ ""","text":"x"}""" ] []
                                |> update (Page.SnapshotReadsMsg (SnapshotReads.ClockRead offset))
                                |> update (Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix now)))
                                |> viewing
                                |> line
                                |> partReads "at" want
                )
                [ ( "a time with milliseconds past the minute", 0, ( today, 1798296187123, "14:43" ) )
                , ( "east of UTC, a report of today that UTC dates yesterday", 120, ( today, 1798237800000, "00:30" ) )

                -- 2026-12-26T03:00Z, which is still the 25th five hours west
                , ( "west of UTC, a report of today that UTC dates tomorrow", -300, ( 1798254000000, 1798250400000, "21:00" ) )
                ]
            )
        , test "shows the text as it is, neither as HTML nor as markdown" <|
            \_ ->
                opened [ """{"id":"r1","at":1798296180000,"text":"**Bold** <b>dk-abc1</b>"}""" ] []
                    |> viewing
                    |> line
                    |> partReads "text" "**Bold** <b>dk-abc1</b>"
        , test "of a report with no text shows the names of its files" <|
            \_ ->
                opened [ """{"id":"r1","at":1798296180000,"files":["shot.png","trace.log"]}""" ] []
                    |> viewing
                    |> line
                    |> Expect.all
                        [ partReads "files" "shot.png, trace.log"
                        , Query.hasNot [ exactText lostText ]
                        ]
        , test "of a report whose line is in no kept log file has its id, its bead and that the text is gone, and no time" <|
            \_ ->
                opened [ """{"id":"r6","bead":"dk-abc1"}""" ] [ renameBead ]
                    |> viewing
                    |> line
                    |> Expect.all
                        [ partReads "id" "r6"
                        , partReads "bead" "dk-abc1"
                        , Query.has [ exactText lostText ]
                        , Query.findAll [ dataPart "at" ] >> Query.count (Expect.equal 0)
                        ]
        ]


beads : Test
beads =
    describe "a line's bead"
        [ test "whose prefix docket knows is a link that opens it" <|
            \_ ->
                opened [ built ] [ renameBead ]
                    |> viewing
                    |> line
                    |> Query.find [ tag "a", dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.toResult
                    |> Result.map beadOpened
                    |> Expect.equal (Ok (Just "dk-abc1"))
        , test "opened from the list leaves the list open" <|
            \_ ->
                opened [ built ] [ renameBead ]
                    |> update (Page.ModalsMsg (Modals.BeadOpened "dk-abc1" ""))
                    |> viewing
                    |> Expect.all
                        [ Query.has [ dataPiece "bead-panel" ]
                        , Query.has [ dataPiece "reports-list" ]
                        ]
        , test "whose prefix docket does not know is plain text, with why it has no state" <|
            \_ ->
                opened
                    [ """{"id":"r6","at":1798275600000,"text":"x","bead":"bs-aqew"}""" ]
                    [ """{"id":"bs-aqew","error":"docket does not know its project"}""" ]
                    |> viewing
                    |> line
                    |> Expect.all
                        [ partReads "bead" "bs-aqew"
                        , Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 0)
                        , partReads "status" "docket does not know its project"
                        ]
        , test "that bd could not read has bd's trouble in the state's place, and no title" <|
            \_ ->
                opened [ built ] [ """{"id":"dk-abc1","error":"bd could not say how far it is"}""" ]
                    |> viewing
                    |> line
                    |> Expect.all
                        [ partReads "bead" "dk-abc1"
                        , partReads "status" "bd could not say how far it is"
                        , Query.findAll [ dataPart "title" ] >> Query.count (Expect.equal 0)
                        ]
        , test "reads its state with a space for each underscore" <|
            \_ ->
                opened [ built ] [ """{"id":"dk-abc1","title":"t","status":"waiting_on_ci"}""" ]
                    |> viewing
                    |> line
                    |> partReads "status" "waiting on ci"
        , describe "of which nothing is known yet has its id and no state"
            (List.map
                (\( name, model ) ->
                    test name <|
                        \_ ->
                            model
                                |> update (Page.ReporterMsg Reporter.ReportListToggled)
                                |> viewing
                                |> line
                                |> Expect.all
                                    [ partReads "bead" "dk-abc1"
                                    , Query.findAll [ dataPart "title" ] >> Query.count (Expect.equal 0)
                                    , Query.findAll [ dataPart "status" ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ ( "before the backlog is read", update (boardArrives [ built ]) atToday )
                , ( "while the backlog says nothing of it", listPage [ built ] [] )
                ]
            )
        ]


following : Test
following =
    describe "the open list follows docket"
        [ test "a report gone into a bead moves there, one whose bead closed leaves, and the count follows" <|
            \_ ->
                opened [ wanted, missed, built ] [ renameBead ]
                    |> update
                        (TestPage.boardChanged
                            (boardOf
                                [ """{"id":"r62","at":1798296180000,"text":"We need a log of events","bead":"dk-abc2"}"""
                                , missed
                                ]
                            )
                        )
                    |> update (backlogArrives [ """{"id":"dk-abc2","title":"Read what happened on the Feed","status":"open"}""" ])
                    |> viewing
                    |> Expect.all
                        [ buttonReads "Reports (1)"
                        , list >> Query.findAll [ dataPart "group" ] >> Query.index 0 >> idsRead [ "r60" ]
                        , list >> Query.findAll [ dataPart "group" ] >> Query.index 1 >> idsRead [ "r62" ]
                        , lineAt 1 >> partReads "title" "Read what happened on the Feed"
                        ]
        , test "a backlog read that changes only a report's bead reaches the page" <|
            \_ ->
                opened [ built ] [ renameBead ]
                    |> update (backlogArrives [ startedBead ])
                    |> viewing
                    |> line
                    |> partReads "status" "in progress"
        , test "a backlog read that changes only a report's bead is recorded in the history" <|
            \_ ->
                fresh
                    |> update (backlogArrives [ renameBead ])
                    |> update (backlogArrives [ startedBead ])
                    |> Page.messages
                    |> Expect.equal [ "BacklogLoaded", "BacklogLoaded" ]
        ]


saved : Test
saved =
    describe "a report of the page"
        [ test "filed with the list open shows it open, with its lines" <|
            \_ ->
                opened [ missed, built ] [ renameBead ]
                    |> Page.encodeModel
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map
                        (viewing
                            >> Expect.all
                                [ list >> Query.findAll [ dataPart "report" ] >> Query.count (Expect.equal 2)
                                , lineAt 1 >> partReads "title" "Rename a session from the page"
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the model did not decode")
        , test "a saved page holds each report's time in milliseconds, left out when unknown" <|
            \_ ->
                opened [ missed, """{"id":"r1","bead":"dk-abc1"}""" ] []
                    |> Page.encodeModel
                    |> Decode.decodeValue (Decode.at [ "board", "reports" ] (Decode.list (Decode.maybe (Decode.field "at" Decode.int))))
                    |> Expect.equal (Ok [ Just 1798291620000, Nothing ])
        , test "saved before the list existed opens with it closed and no report" <|
            \_ ->
                Decode.decodeString Page.modelDecoder
                    """{"page":"page-1","board":{"seq":1,"sessions":[]},"backlog":{"seq":0,"workspace":"","projects":[]},"typed":{},"open":[],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false}"""
                    |> Result.map
                        (\model ->
                            ( model.reporter.reportList, model.board.reports, Maybe.map .reportBeads model.backlogSection.backlog )
                        )
                    |> Expect.equal (Ok ( False, [], Just [] ))
        ]



-- DATA


{-| 2026-12-26T15:00Z.
-}
today : Int
today =
    1798297200000


wanted : String
wanted =
    """{"id":"r62","at":1798296180000,"text":"We need a log of events"}"""


missed : String
missed =
    """{"id":"r60","at":1798291620000,"text":"I missed a permission prompt"}"""


built : String
built =
    """{"id":"r56","at":1798193820000,"text":"Rename the sessions","bead":"dk-abc1"}"""


renameBead : String
renameBead =
    """{"id":"dk-abc1","title":"Rename a session from the page","status":"open"}"""


startedBead : String
startedBead =
    """{"id":"dk-abc1","title":"Rename a session from the page","status":"in_progress"}"""


lostText : String
lostText =
    "its text is no longer in docket's log files"


dkBoard : Snapshot.Snapshot
dkBoard =
    { emptyBoard | prefixes = [ "dk" ] }


{-| The snapshot as read from docket's JSON with these reports.
-}
boardRead : List String -> Result Decode.Error Snapshot.Snapshot
boardRead reports =
    Decode.decodeString Snapshot.decoder
        ("""{"seq":1,"prefixes":["dk"],"sessions":[],"reports":[""" ++ String.join "," reports ++ "]}")


boardOf : List String -> Snapshot.Snapshot
boardOf reports =
    boardRead reports |> Result.withDefault dkBoard


boardArrives : List String -> Page.Msg
boardArrives reports =
    TestPage.boardLoadedWith Nothing (boardRead reports |> Result.mapError (Decode.errorToString >> Http.BadBody))


backlogArrives : List String -> Page.Msg
backlogArrives reportBeads =
    Page.BacklogSectionMsg
        (BacklogSection.BacklogLoaded
            (Decode.decodeString Backlog.decoder
                ("""{"projects":[],"reportBeads":[""" ++ String.join "," reportBeads ++ "]}")
                |> Result.mapError Decode.errorToString
            )
        )


{-| A page in UTC whose latest reply arrived today.
-}
atToday : Page.Model
atToday =
    update (Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix today))) fresh


listPage : List String -> List String -> Page.Model
listPage reports reportBeads =
    atToday
        |> update (boardArrives reports)
        |> update (backlogArrives reportBeads)


opened : List String -> List String -> Page.Model
opened reports reportBeads =
    update (Page.ReporterMsg Reporter.ReportListToggled) (listPage reports reportBeads)



-- LOOKING


buttonReads : String -> Query.Single msg -> Expect.Expectation
buttonReads words =
    Query.find [ dataPiece "reports-button" ] >> Query.has [ exactText words ]


list : Query.Single msg -> Query.Single msg
list =
    Query.find [ dataPiece "reports-list" ]


{-| The only line of the list.
-}
line : Query.Single msg -> Query.Single msg
line =
    list >> Query.find [ dataPart "report" ]


{-| The line at this place in the list, from 0.
-}
lineAt : Int -> Query.Single msg -> Query.Single msg
lineAt index =
    list >> Query.findAll [ dataPart "report" ] >> Query.index index


partReads : String -> String -> Query.Single msg -> Expect.Expectation
partReads name words =
    Query.find [ dataPart name ] >> Query.has [ exactText words ]


{-| The ids of a group's lines, in order.
-}
idsRead : List String -> Query.Single msg -> Expect.Expectation
idsRead ids =
    Query.findAll [ dataPart "report" ]
        >> Expect.all
            (Query.count (Expect.equal (List.length ids))
                :: List.indexedMap (\index reportId -> Query.index index >> partReads "id" reportId) ids
            )


beadOpened : Page.Msg -> Maybe String
beadOpened msg =
    case msg of
        Page.ModalsMsg (Modals.BeadOpened beadId _) ->
            Just beadId

        _ ->
            Nothing


escapeInField : Encode.Value
escapeInField =
    Encode.object
        [ ( "key", Encode.string "Escape" )
        , ( "target", Encode.object [ ( "tagName", Encode.string "TEXTAREA" ) ] )
        ]
