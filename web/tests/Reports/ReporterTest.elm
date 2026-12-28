module Reports.ReporterTest exposing (suite)

import Backlog.BacklogSection as BacklogSection
import Connection.RecordShape as RecordShape
import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Dict
import Expect
import Fixtures exposing (cardWithDetail, emptyBoard, emptyUnit)
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.HeldShift as HeldShift
import Kit.RichText as RichText
import Main
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page as Page
import Page.PageKeys as PageKeys
import Reports.Reporter as Reporter
import Sessions.Rename as Rename
import Sessions.StartForm as StartForm
import State.Changes.UnsentReports as UnsentReports
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, id, tag, text)
import TestPage exposing (apply, flags, fresh, update, viewing)
import TestQuery exposing (openAttribute)
import Threads.Threads as Threads
import Time
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "the reporter and the restore"
        [ describe "the Report button"
            [ test "an empty board shows it" <|
                \_ -> viewing fresh |> Query.has [ id "report-button", text "Report" ]
            , test "a restoring page shows it and no board" <|
                \_ ->
                    viewing restoring
                        |> Expect.all
                            [ Query.has [ id "report-button", text "Report" ]
                            , Query.hasNot [ id "card-c1" ]
                            ]
            , test "a failed restore shows it" <|
                \_ ->
                    viewing (update (Page.ReportLoaded (Err "No report r9")) restoring)
                        |> Query.has [ id "report-button" ]
            , test "tapping it produces ReportOpened" <|
                \_ ->
                    viewing fresh
                        |> Query.find [ id "report-button" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Page.ReporterMsg Reporter.ReportOpened)
            ]
        , describe "the box"
            [ test "it is closed at first" <|
                \_ -> viewing fresh |> Query.hasNot [ id "report-box" ]
            , test "ReportOpened shows a text field, a multiple file input, File and Cancel" <|
                \_ ->
                    viewing (update (Page.ReporterMsg Reporter.ReportOpened) fresh)
                        |> Query.find [ id "report-box" ]
                        |> Expect.all
                            [ Query.has [ tag "textarea", id "report-text" ]
                            , Query.has [ tag "input", id "report-files", attribute (Html.Attributes.type_ "file"), attribute (Html.Attributes.multiple True) ]
                            , Query.has [ tag "button", id "report-send", text "File" ]
                            , Query.has [ tag "button", id "report-cancel", text "Cancel" ]
                            , Query.hasNot [ id "report-error" ]
                            ]
            , test "ReportOpened leaves typed answers and open details as they were" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Page.ReporterMsg Reporter.ReportOpened)
                        |> viewing
                        |> Expect.all
                            [ Query.has [ id "report-box" ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            , Query.find [ tag "details" ] >> Query.has [ openAttribute ]
                            ]
            , test "ReportClosed closes the box and leaves typed answers and open details as they were" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Page.ReporterMsg Reporter.ReportOpened)
                        |> update (Page.ReporterMsg Reporter.ReportClosed)
                        |> viewing
                        |> Expect.all
                            [ Query.hasNot [ id "report-box" ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            , Query.find [ tag "details" ] >> Query.has [ openAttribute ]
                            ]
            , test "typing shows the text in the field" <|
                \_ ->
                    update (Page.ReporterMsg Reporter.ReportOpened) fresh
                        |> update (Page.ReporterMsg (Reporter.ReportTyped "too small"))
                        |> viewing
                        |> Query.find [ id "report-text" ]
                        |> Query.has [ attribute (Html.Attributes.value "too small") ]
            , test "a whole board with a higher seq, as after a new log file, keeps the typed text" <|
                \_ ->
                    fresh
                        |> update (TestPage.boardLoaded (shopBoard 1 [ sentCard ]))
                        |> update (Page.ReporterMsg Reporter.ReportOpened)
                        |> update (Page.ReporterMsg (Reporter.ReportTyped "x"))
                        |> update (TestPage.boardLoaded (shopBoard 2 [ openCard ]))
                        |> viewing
                        |> Expect.all
                            [ Query.has [ id "card-c2" ]
                            , Query.find [ id "report-text" ] >> Query.has [ attribute (Html.Attributes.value "x") ]
                            ]
            , test "closing and opening again drops the typed text" <|
                \_ ->
                    update (Page.ReporterMsg Reporter.ReportOpened) fresh
                        |> update (Page.ReporterMsg (Reporter.ReportTyped "never mind"))
                        |> update (Page.ReporterMsg Reporter.ReportClosed)
                        |> update (Page.ReporterMsg Reporter.ReportOpened)
                        |> viewing
                        |> Query.find [ id "report-text" ]
                        |> Query.has [ attribute (Html.Attributes.value "") ]
            , test "closing after typing closes the box, drops the text and issues no command" <|
                \_ ->
                    let
                        ( closed, cmd ) =
                            update (Page.ReporterMsg Reporter.ReportOpened) fresh
                                |> update (Page.ReporterMsg (Reporter.ReportTyped "never mind"))
                                |> Main.update (Page.ReporterMsg Reporter.ReportClosed)
                    in
                    Expect.all
                        [ \_ -> Expect.equal Cmd.none cmd
                        , \_ -> Page.encodeModel closed |> Expect.equal (Page.encodeModel fresh)
                        , \_ -> viewing closed |> Query.hasNot [ id "report-box" ]
                        , \_ -> update (Page.ReporterMsg Reporter.ReportOpened) closed |> viewing |> Query.find [ id "report-text" ] |> Query.has [ attribute (Html.Attributes.value "") ]
                        ]
                        ()
            , test "typing in the field produces ReportTyped" <|
                \_ ->
                    viewing (update (Page.ReporterMsg Reporter.ReportOpened) fresh)
                        |> Query.find [ id "report-text" ]
                        |> Event.simulate (Event.input "too small")
                        |> Event.expect (Page.ReporterMsg (Reporter.ReportTyped "too small"))
            , test "pressing File produces ReportSubmitted" <|
                \_ ->
                    viewing (update (Page.ReporterMsg Reporter.ReportOpened) fresh)
                        |> Query.find [ id "report-send" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Page.ReporterMsg Reporter.ReportSubmitted)
            , test "pressing Cancel produces ReportClosed" <|
                \_ ->
                    viewing (update (Page.ReporterMsg Reporter.ReportOpened) fresh)
                        |> Query.find [ id "report-cancel" ]
                        |> Event.simulate Event.click
                        |> Event.expect (Page.ReporterMsg Reporter.ReportClosed)
            , test "Enter in the text field produces ReportSubmitted" <|
                \_ ->
                    viewing (update (Page.ReporterMsg Reporter.ReportOpened) fresh)
                        |> Query.find [ id "report-text" ]
                        |> Event.simulate (keydown "Enter" False)
                        |> Event.expect (Page.ReporterMsg Reporter.ReportSubmitted)
            , test "Shift+Enter in the text field produces nothing" <|
                \_ ->
                    viewing (update (Page.ReporterMsg Reporter.ReportOpened) fresh)
                        |> Query.find [ id "report-text" ]
                        |> Event.simulate (keydown "Enter" True)
                        |> Event.toResult
                        |> Result.toMaybe
                        |> Expect.equal Nothing
            ]
        , describe "filing"
            [ test "blank text and no file does nothing: no request, no command, the box stays" <|
                \_ ->
                    let
                        blank : Page.Model
                        blank =
                            update (Page.ReporterMsg Reporter.ReportOpened) fresh |> update (Page.ReporterMsg (Reporter.ReportTyped "   "))
                    in
                    Expect.all
                        [ \m -> Main.requestsFor m (Page.ReporterMsg Reporter.ReportSubmitted) |> Expect.equal []
                        , \m -> Main.update (Page.ReporterMsg Reporter.ReportSubmitted) m |> Tuple.second |> Expect.equal Cmd.none
                        , \m -> update (Page.ReporterMsg Reporter.ReportSubmitted) m |> Page.encodeModel |> Expect.equal (Page.encodeModel m)
                        , \m ->
                            update (Page.ReporterMsg Reporter.ReportSubmitted) m
                                |> viewing
                                |> Query.find [ id "report-text" ]
                                |> Query.has [ attribute (Html.Attributes.value "   ") ]
                        , \m -> viewing m |> Query.has [ id "report-box" ]
                        ]
                        blank
            , test "text starts the filing and keeps the box open" <|
                \_ ->
                    let
                        ( after, cmd ) =
                            update (Page.ReporterMsg Reporter.ReportOpened) fresh
                                |> update (Page.ReporterMsg (Reporter.ReportTyped "too small"))
                                |> Main.update (Page.ReporterMsg Reporter.ReportSubmitted)
                    in
                    Expect.all
                        [ \_ -> Expect.notEqual Cmd.none cmd
                        , \_ -> viewing after |> Query.has [ id "report-box" ]
                        ]
                        ()
            , test "there is no notice until something sets one" <|
                \_ -> viewing fresh |> Query.hasNot [ id "report-notice" ]
            ]
        , describe "Enter in the box on a phone"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            TestPage.phone
                                |> update (Page.ReporterMsg Reporter.ReportOpened)
                                |> onReportBox (Event.input "The total is off.")
                                |> (\m -> List.foldl onReportBox m row.since)
                                |> enterInReportBox row.shiftKey
                                |> Expect.equal row.want
                )
                [ { name = "Enter with the Shift the phone turned on by itself files the report"
                  , since = []
                  , shiftKey = True
                  , want = { filed = Just "The total is off.", box = Just "The total is off." }
                  }
                , { name = "a tap on Shift then Enter files nothing and makes a new line"
                  , since = [ TestPage.keyDown "Shift" True, TestPage.keyUp "Shift" ]
                  , shiftKey = True
                  , want = { filed = Nothing, box = Just "The total is off.\n" }
                  }
                , { name = "a letter typed after a tap on Shift lets Enter file again"
                  , since = [ TestPage.keyDown "Shift" True, TestPage.keyUp "Shift", Event.input "The total is off.S" ]
                  , shiftKey = True
                  , want = { filed = Just "The total is off.S", box = Just "The total is off.S" }
                  }
                ]
            )
        , describe "keyDecoder"
            [ test "~ outside a field opens the reporter" <|
                \_ -> key "~" "BODY" False |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "~ in an INPUT fails" <|
                \_ -> key "~" "INPUT" False |> Result.toMaybe |> Expect.equal Nothing
            , test "~ in a TEXTAREA fails" <|
                \_ -> key "~" "TEXTAREA" False |> Result.toMaybe |> Expect.equal Nothing
            , test "~ in a content-editable element fails" <|
                \_ -> key "~" "DIV" True |> Result.toMaybe |> Expect.equal Nothing
            , test "Escape decodes to EscapePressed" <|
                \_ -> key "Escape" "BODY" False |> Expect.equal (Ok Page.EscapePressed)
            , test "Escape inside the reporter's text field decodes to EscapePressed" <|
                \_ -> key "Escape" "TEXTAREA" False |> Expect.equal (Ok Page.EscapePressed)
            , describe "Escape with a modifier held decodes to EscapePressed"
                (List.concatMap
                    (\( modName, mods ) ->
                        [ test (modName ++ " outside a field") <|
                            \_ -> keyWith "Escape" "Escape" "BODY" False mods |> Expect.equal (Ok Page.EscapePressed)
                        , test (modName ++ " inside the reporter's text field") <|
                            \_ -> keyWith "Escape" "Escape" "TEXTAREA" False mods |> Expect.equal (Ok Page.EscapePressed)
                        ]
                    )
                    [ ( "Ctrl", { noMods | ctrl = True } )
                    , ( "Meta", { noMods | meta = True } )
                    , ( "Alt", { noMods | alt = True } )
                    ]
                )
            , test "any other key fails" <|
                \_ -> key "a" "BODY" False |> Result.toMaybe |> Expect.equal Nothing
            , test "opens on the Backquote key whatever character it types, as § does" <|
                \_ -> keyWith "§" "Backquote" "BODY" False noMods |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "opens on the Backquote key typing a backtick" <|
                \_ -> keyWith "`" "Backquote" "BODY" False noMods |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "opens on the Backquote key typing a dead key" <|
                \_ -> keyWith "Dead" "Backquote" "BODY" False noMods |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "opens on the Backquote key typing ½" <|
                \_ -> keyWith "½" "Backquote" "BODY" False noMods |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "opens on the Backquote key typing |" <|
                \_ -> keyWith "|" "Backquote" "BODY" False noMods |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "opens on the Backquote key typing ~ with Shift" <|
                \_ -> keyWith "~" "Backquote" "BODY" False { noMods | shift = True } |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "opens on ~ typed by another key" <|
                \_ -> keyWith "~" "Digit1" "BODY" False noMods |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "does not open on the Backquote key in an INPUT" <|
                \_ -> keyWith "§" "Backquote" "INPUT" False noMods |> Result.toMaybe |> Expect.equal Nothing
            , test "does not open on the Backquote key in a TEXTAREA" <|
                \_ -> keyWith "§" "Backquote" "TEXTAREA" False noMods |> Result.toMaybe |> Expect.equal Nothing
            , test "does not open on the Backquote key in a contenteditable" <|
                \_ -> keyWith "§" "Backquote" "DIV" True noMods |> Result.toMaybe |> Expect.equal Nothing
            , test "opens on the Backquote key with Ctrl and Alt held" <|
                \_ -> keyWith "§" "Backquote" "BODY" False { noMods | ctrl = True, alt = True } |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "opens on the Backquote key with Shift, Ctrl, Alt and Meta all held" <|
                \_ -> keyWith "§" "Backquote" "BODY" False { shift = True, ctrl = True, alt = True, meta = True } |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "? outside a field decodes to KeyListToggled" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | shift = True } False) |> Expect.equal (Ok (Page.KeyListMsg KeyList.KeyListToggled))
            , test "? typed without Shift decodes to KeyListToggled" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False noMods False) |> Expect.equal (Ok (Page.KeyListMsg KeyList.KeyListToggled))
            , test "? in an INPUT fails" <|
                \_ -> keyIn fresh (keyJson "?" "INPUT" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? in a TEXTAREA fails" <|
                \_ -> keyIn fresh (keyJson "?" "TEXTAREA" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? in a content-editable element fails" <|
                \_ -> keyIn fresh (keyJson "?" "DIV" True noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? with Ctrl held fails" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | ctrl = True } False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? with Meta held fails" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | meta = True } False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? with Alt held fails" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False { noMods | alt = True } False) |> Result.toMaybe |> Expect.equal Nothing
            , test "? on an auto-repeat fails, so holding it opens the list once" <|
                \_ -> keyIn fresh (keyJson "?" "BODY" False noMods True) |> Result.toMaybe |> Expect.equal Nothing
            , test "? decodes on a board with a focused card" <|
                \_ -> keyIn focusedBoard (keyJson "?" "BODY" False noMods False) |> Expect.equal (Ok (Page.KeyListMsg KeyList.KeyListToggled))
            , test "Escape with no typing decodes to EscapePressed" <|
                \_ -> keyIn focusedBoard (keyJson "Escape" "BODY" False noMods False) |> Expect.equal (Ok Page.EscapePressed)
            , test "Escape while an answer field has the cursor fails, since the card's Escape only leaves the field" <|
                \_ -> keyIn typingBoard (keyJson "Escape" "TEXTAREA" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "Escape while an answer field has the cursor fails with a bead open too, so the bead stays" <|
                \_ -> keyIn (typingBoard |> update (Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"))) (keyJson "Escape" "TEXTAREA" False noMods False) |> Result.toMaybe |> Expect.equal Nothing
            , test "Escape in the reporter's text field decodes to EscapePressed even with an answer field's typing set" <|
                \_ -> keyIn typingWithReporter (keyJson "Escape" "TEXTAREA" False noMods False) |> Expect.equal (Ok Page.EscapePressed)
            , test "~ keeps opening the reporter on a board with a typing-free focused card" <|
                \_ -> keyIn focusedBoard (keyJson "~" "BODY" False noMods False) |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            , test "the Backquote key keeps opening the reporter on a board with a focused card" <|
                \_ -> keyIn focusedBoard (keyJsonCode "§" "Backquote" "BODY" False noMods) |> Expect.equal (Ok (Page.ReporterMsg Reporter.ReportOpened))
            ]
        , describe "messages" (List.map historyRow historyRows)
        , describe "the steps a filed report lists"
            [ test "500 steps are all listed, oldest first" <|
                \_ ->
                    apply (Page.ReporterMsg Reporter.ReportOpened :: List.repeat 498 Page.Started ++ [ Page.NoOp ]) fresh
                        |> listed
                        |> Expect.equal (Ok ("ReportOpened" :: List.repeat 498 "Started" ++ [ "NoOp" ]))
            , test "of 501 steps the newest 500 are listed" <|
                \_ ->
                    apply (Page.ReporterMsg Reporter.ReportOpened :: Page.ReporterMsg Reporter.ReportClosed :: List.repeat 498 Page.Started ++ [ Page.NoOp ]) fresh
                        |> listed
                        |> Expect.equal (Ok ("ReportClosed" :: List.repeat 498 "Started" ++ [ "NoOp" ]))
            , test "a report filed from an opened one lists the names that one held, then the steps since" <|
                \_ ->
                    restoring
                        |> update (Page.ReportLoaded (Ok { messages = [ "ReportOpened", "ReportTyped" ], scroll = { x = 0, y = 0 }, model = Just fresh }))
                        |> update (typed 1)
                        |> listed
                        |> Expect.equal (Ok [ "ReportOpened", "ReportTyped", "ReportLoaded", "TypedChanged" ])
            , test "the names an opened report held count towards the 500" <|
                \_ ->
                    restoring
                        |> update (Page.ReportLoaded (Ok { messages = "ReportOpened" :: "ReportClosed" :: List.repeat 497 "Started" ++ [ "NoOp" ], scroll = { x = 0, y = 0 }, model = Just fresh }))
                        |> update (typed 1)
                        |> listed
                        |> Expect.equal (Ok (List.repeat 497 "Started" ++ [ "NoOp", "ReportLoaded", "TypedChanged" ]))
            ]
        , describe "restore"
            [ test "a saved page that left the field opens with the card focused and not typing" <|
                \_ ->
                    let
                        live : Page.Model
                        live =
                            withTypedAndDetail
                                |> update (Page.ThreadsMsg (Threads.FieldFocused "c1"))
                                |> update (Page.ThreadsMsg (Threads.FieldBlurred "c1"))
                    in
                    update (Page.ReportLoaded (reportOf live)) restoring
                        |> Expect.all
                            [ .threads >> .typing >> Expect.equal Nothing
                            , viewing >> Query.find [ id "card-c1" ] >> Query.has [ attribute (Html.Attributes.attribute "data-place" "focused") ]
                            ]
            , test "a report filed with the report box open and typed in opens with the box closed, the detail open and the text typed" <|
                \_ ->
                    let
                        live : Page.Model
                        live =
                            withTypedAndDetail
                                |> update (Page.ReporterMsg Reporter.ReportOpened)
                                |> update (Page.ReporterMsg (Reporter.ReportTyped "too small"))
                    in
                    update (Page.ReportLoaded (reportOf live)) restoring
                        |> viewing
                        |> Expect.all
                            [ Query.hasNot [ id "report-box" ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "maybe 80") ]
                            , Query.find [ tag "details" ] >> Query.has [ openAttribute ]
                            ]
            , test "a report from before this change opens from its saved state, its messages not run again" <|
                \_ ->
                    let
                        saved : Page.Model
                        saved =
                            update (Page.ThreadsMsg (Threads.TypedChanged "c1" "Ledger")) withTypedAndDetail

                        body : String
                        body =
                            Encode.encode 0
                                (Encode.object
                                    [ ( "restoreFrom", Encode.string "model" )
                                    , ( "model", Page.encodeModel saved )
                                    , ( "messages", Encode.list identity [ oldTyped "stale" ] )
                                    , ( "scroll", Encode.object [ ( "x", Encode.float 0 ), ( "y", Encode.float 0 ) ] )
                                    ]
                                )
                    in
                    update (Page.ReportLoaded (Page.reportResult "r1" (Http.GoodStatus_ metadata200 body))) restoring
                        |> viewing
                        |> Expect.all
                            [ Query.hasNot [ id "report-notice" ]
                            , Query.find [ id "card-c1" ] >> Query.find [ tag "textarea" ] >> Query.has [ attribute (Html.Attributes.value "Ledger") ]
                            , Query.find [ tag "details" ] >> Query.has [ openAttribute ]
                            ]
            , test "a report whose saved state holds a read backlog, a focused bead, open choices, a tick, a folded project and a label search opens with all six as they were" <|
                \_ ->
                    let
                        body : String
                        body =
                            Encode.encode 0
                                (Encode.object
                                    [ ( "restoreFrom", Encode.string "model" )
                                    , ( "model", savedWith savedBacklogTab )
                                    , ( "messages", Encode.list identity [] )
                                    , ( "scroll", Encode.object [ ( "x", Encode.float 0 ), ( "y", Encode.float 0 ) ] )
                                    ]
                                )
                    in
                    update (Page.ReportLoaded (Page.reportResult "r1" (Http.GoodStatus_ metadata200 body))) restoring
                        |> Page.encodeModel
                        |> Decode.decodeValue (fieldsNamed (List.map Tuple.first savedBacklogTab))
                        |> Expect.equal (Ok (List.map (Tuple.mapSecond (Encode.encode 0)) savedBacklogTab))
            , test "a saved focused bead and open choices are read as the focus and the open choices, not exchanged" <|
                \_ ->
                    savedWith savedBacklogTab
                        |> Decode.decodeValue BacklogSection.decoder
                        |> Result.map (\state -> ( state.focusedBead, state.choosing ))
                        |> Expect.equal (Ok ( Just { project = "/work/shop", id = "sh-1" }, Just { project = "/work/shop", id = "sh-2" } ))
            ]
        , describe "a report with no saved state"
            [ test "says it is too old to open" <|
                \_ ->
                    update (Page.ReportLoaded tooOld) restoring
                        |> viewing
                        |> Query.find [ id "report-notice" ]
                        |> Query.has [ exactText "This report is too old to open in this docket." ]
            , test "draws nothing from its messages" <|
                \_ ->
                    update (Page.ReportLoaded tooOld) restoring
                        |> viewing
                        |> Query.hasNot [ id "card-c1" ]
            , test "polls for the present board" <|
                \_ ->
                    update (Page.ReportLoaded tooOld) restoring
                        |> (\m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick))
                        |> Expect.equal [ Requests.boardRequest "page-1" 0 Nothing ]
            , test "asks for the present board at once" <|
                \_ ->
                    Main.update (Page.ReportLoaded tooOld) restoring
                        |> Tuple.second
                        |> Expect.notEqual Cmd.none
            , test "shows the present board once it arrives" <|
                \_ ->
                    restoring
                        |> update (Page.ReportLoaded tooOld)
                        |> update (TestPage.boardLoaded Fixtures.board)
                        |> viewing
                        |> Query.has [ id "card-c1" ]
            ]
        , describe "encodeModel"
            [ test "holds the page id, the board, the typed texts and the open details" <|
                \_ ->
                    Page.encodeModel withTypedAndDetail
                        |> Encode.encode 0
                        |> Expect.all
                            [ String.contains "page-1" >> Expect.equal True
                            , String.contains "Which port?" >> Expect.equal True
                            , String.contains "maybe 80" >> Expect.equal True
                            , String.contains "Today" >> Expect.equal True
                            ]
            , test "is exactly the page id, board, typed texts, open details, option details, focus, typing, the bead panel, the scroll flag, the key list and the report list" <|
                \_ ->
                    fresh
                        |> update (TestPage.boardLoaded { emptyBoard | seq = 1 })
                        |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
                        |> update (Page.ThreadsMsg (Threads.TypedChanged "c1" "maybe 80"))
                        |> Page.encodeModel
                        |> Encode.encode 0
                        |> RecordShape.textShape
                        |> Expect.equal
                            (RecordShape.textShape
                                """{"page":"page-1","board":{"seq":1,"home":"","prefixes":[],"sessions":[],"units":[],"running":[],"reports":[]},"typed":{"c1":"maybe 80"},"open":[{"card":"c1","title":"Today"}],"optionDetails":{},"focused":null,"typing":null,"bead":null,"file":null,"scrollPending":false,"keyList":false,"reportList":false}"""
                            )
            , test "holds no bead panel until one is opened" <|
                \_ ->
                    fresh
                        |> Page.encodeModel
                        |> Decode.decodeValue (Decode.field "bead" (Decode.null "closed"))
                        |> Expect.equal (Ok "closed")
            , test "holds each card's shown option details as card id to option text" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "9090"))
                        |> Page.encodeModel
                        |> Encode.encode 0
                        |> String.contains "\"optionDetails\":{\"c1\":\"9090\"}"
                        |> Expect.equal True
            , test "modelDecoder reads back the shown option details" <|
                \_ ->
                    let
                        live : Page.Model
                        live =
                            withTypedAndDetail
                                |> update (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "9090"))
                    in
                    Decode.decodeValue Page.modelDecoder (Page.encodeModel live)
                        |> Result.map (Page.encodeModel >> Encode.encode 0)
                        |> Expect.equal (Ok (Encode.encode 0 (Page.encodeModel live)))
            , test "the decoded model shows the option details box" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Page.ThreadsMsg (Threads.OptionDetailsKeyed "c1" "9090"))
                        |> Page.encodeModel
                        |> Decode.decodeValue Page.modelDecoder
                        |> Result.map (viewing >> Query.has [ id "option-details-c1" ])
                        |> Result.withDefault (Expect.fail "the model did not decode")
            , test "modelDecoder reads back what encodeModel wrote" <|
                \_ ->
                    Decode.decodeValue Page.modelDecoder (Page.encodeModel withTypedAndDetail)
                        |> Result.map (Page.encodeModel >> Encode.encode 0)
                        |> Expect.equal (Ok (Encode.encode 0 (Page.encodeModel withTypedAndDetail)))
            , test "holds the focused and typing card ids" <|
                \_ ->
                    withTypedAndDetail
                        |> update (Page.ThreadsMsg (Threads.FieldFocused "c1"))
                        |> Page.encodeModel
                        |> Encode.encode 0
                        |> Expect.all
                            [ String.contains "\"focused\":\"c1\"" >> Expect.equal True
                            , String.contains "\"typing\":\"c1\"" >> Expect.equal True
                            ]
            , test "modelDecoder reads back the focused and typing card ids" <|
                \_ ->
                    let
                        live : Page.Model
                        live =
                            withTypedAndDetail
                                |> update (Page.ThreadsMsg (Threads.FieldFocused "c1"))
                    in
                    Decode.decodeValue Page.modelDecoder (Page.encodeModel live)
                        |> Result.map (Page.encodeModel >> Encode.encode 0)
                        |> Expect.equal (Ok (Encode.encode 0 (Page.encodeModel live)))
            , test "leaves out the reporter's state" <|
                \_ ->
                    update (Page.ReporterMsg Reporter.ReportOpened) withTypedAndDetail
                        |> update (Page.ReporterMsg (Reporter.ReportTyped "too small"))
                        |> Page.encodeModel
                        |> Encode.encode 0
                        |> Expect.equal (Encode.encode 0 (Page.encodeModel withTypedAndDetail))
            , test "leaves out the message history" <|
                \_ ->
                    update (Page.SnapshotReadsMsg SnapshotReads.Tick) withTypedAndDetail
                        |> Page.encodeModel
                        |> Encode.encode 0
                        |> Expect.equal (Encode.encode 0 (Page.encodeModel withTypedAndDetail))
            ]
        , describe "reportDecoder"
            [ test "reads each message's type, old and new alike, and the scroll, and ignores the other fields" <|
                \_ ->
                    Decode.decodeString Page.reportDecoder
                        """{"id":"r1","text":"t","build":"b","attachments":[],"model":{},"messages":[{"type":"TypedChanged","card":"c1","text":"Ledger"},{"type":"FileClosed"}],"scroll":{"x":1.5,"y":20}}"""
                        |> Result.map (\r -> ( r.messages, r.scroll ))
                        |> Expect.equal (Ok ( [ "TypedChanged", "FileClosed" ], { x = 1.5, y = 20 } ))
            ]
        , describe "reportResult"
            [ test "a 404 for r9 is No report r9" <|
                \_ ->
                    Page.reportResult "r9" (Http.BadStatus_ metadata404 """{"error":"No report r9"}""")
                        |> Expect.equal (Err "No report r9")
            , test "a good reply decodes the report's messages and scroll" <|
                \_ ->
                    Page.reportResult "r1" (Http.GoodStatus_ metadata200 """{"id":"r1","messages":[{"type":"Started"}],"scroll":{"x":1.5,"y":20}}""")
                        |> Expect.equal (Ok { messages = [ "Started" ], scroll = { x = 1.5, y = 20 }, model = Nothing })
            ]
        , describe "boardResponse"
            [ test "a 304 is BoardUnchanged" <|
                \_ ->
                    TestPage.boardResponse (Http.BadStatus_ { metadata200 | statusCode = 304, statusText = "Not Modified" } "")
                        |> Expect.equal (Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged)
            , test "a 500 is a failed load with no tag" <|
                \_ ->
                    TestPage.boardResponse (Http.BadStatus_ { metadata200 | statusCode = 500, statusText = "Internal Server Error" } "")
                        |> Expect.equal (TestPage.boardLoadedWith Nothing (Err (Http.BadStatus 500)))
            , test "a network error is a failed load with no tag" <|
                \_ ->
                    TestPage.boardResponse Http.NetworkError_
                        |> Expect.equal (TestPage.boardLoadedWith Nothing (Err Http.NetworkError))
            , test "a timeout is a failed load with no tag" <|
                \_ ->
                    TestPage.boardResponse Http.Timeout_
                        |> Expect.equal (TestPage.boardLoadedWith Nothing (Err Http.Timeout))
            , test "a 200 marked whole is the board loaded, with its etag header" <|
                \_ ->
                    TestPage.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"a1b2c3d4e5f60718\"" ) ] } boardJson)
                        |> Expect.equal (TestPage.boardLoadedWith (Just "\"a1b2c3d4e5f60718\"") (Ok { emptyBoard | sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            , test "a 200 not marked whole is the changes, with its etag header" <|
                \_ ->
                    TestPage.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"a1b2c3d4e5f60718\"" ) ] } changesJson)
                        |> Expect.equal (TestPage.boardChangedWith (Just "\"a1b2c3d4e5f60718\"") changes)
            , test "changes whose etag is not a quoted 16 hex digit tag carry no tag" <|
                \_ ->
                    TestPage.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "*" ) ] } changesJson)
                        |> Expect.equal (TestPage.boardChangedWith Nothing changes)
            , test "a 200 whose etag is not a quoted 16 hex digit tag carries the board and no tag" <|
                \_ ->
                    TestPage.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "*" ) ] } boardJson)
                        |> Expect.equal (TestPage.boardLoadedWith Nothing (Ok { emptyBoard | sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            , test "a 200 whose etag is 18 characters with a newline inside the quotes carries no tag" <|
                \_ ->
                    TestPage.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"a1b2c3d4e5f6071\n\"" ) ] } boardJson)
                        |> Expect.equal (TestPage.boardLoadedWith Nothing (Ok { emptyBoard | sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            , test "a 200 whose etag is 18 characters of upper case hex carries no tag" <|
                \_ ->
                    TestPage.boardResponse (Http.GoodStatus_ { metadata200 | headers = Dict.fromList [ ( "etag", "\"A1B2C3D4E5F60718\"" ) ] } boardJson)
                        |> Expect.equal (TestPage.boardLoadedWith Nothing (Ok { emptyBoard | sessions = [ Fixtures.session [ Fixtures.cardWithDetail ] ] }))
            ]
        , describe "restoring page"
            [ test "starting requests only the report fetch" <|
                \_ ->
                    Main.requestsFor restoring Page.Started
                        |> Expect.equal [ Requests.reportFetchRequest "page-1" "r1" ]
            , test "a tick requests nothing" <|
                \_ ->
                    Main.requestsFor restoring (Page.SnapshotReadsMsg SnapshotReads.Tick)
                        |> Expect.equal []
            , test "once a report is loaded the page polls the board again, from the saved board's seq" <|
                \_ ->
                    update (Page.ReportLoaded (reportOf withTypedAndDetail)) restoring
                        |> (\m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick))
                        |> Expect.equal [ Requests.boardRequest "page-1" 1 Nothing ]
            , test "actions still work on a restored page" <|
                \_ ->
                    update (Page.ReportLoaded (reportOf withTypedAndDetail)) restoring
                        |> (\m -> Main.requestsFor m (Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080")))
                        |> Expect.equal [ Requests.answerRequest "page-1" "page-1:1" "c1" "8080" ]
            , test "a report that could not be loaded shows its text as the notice" <|
                \_ ->
                    update (Page.ReportLoaded (Err "No report r1")) restoring
                        |> viewing
                        |> Query.find [ id "report-notice" ]
                        |> Query.has [ exactText "No report r1" ]
            , test "a report that could not be loaded goes on to the board and polls" <|
                \_ ->
                    let
                        failed : Page.Model
                        failed =
                            update (Page.ReportLoaded (Err "No report r1")) restoring
                    in
                    Expect.all
                        [ \m -> Main.requestsFor m Page.Started |> Expect.equal [ Requests.boardRequest "page-1" 0 Nothing, Requests.backlogRequest "page-1" ]
                        , \m -> Main.requestsFor m (Page.SnapshotReadsMsg SnapshotReads.Tick) |> Expect.equal [ Requests.boardRequest "page-1" 0 Nothing ]
                        ]
                        failed
            ]
        , describe "cases no browser test runs"
            [ test "a project folded while every card was sent is still folded when a report with a later card restores" <|
                \_ ->
                    let
                        live : Page.Model
                        live =
                            fresh
                                |> update (Page.TabOpened "work")
                                |> update (TestPage.boardLoaded (shopBoard 1 [ sentCard ]))
                                |> update (Page.WorkSectionMsg (WorkSection.ProjectToggled "shop"))
                                |> update (TestPage.boardLoaded (shopBoard 2 [ sentCard, openCard ]))

                        loaded : Result String Page.Report
                        loaded =
                            TestPage.filedPage { x = 0, y = 0 } live
                                |> Decode.decodeValue Page.reportDecoder
                                |> Result.mapError Decode.errorToString
                    in
                    update (Page.ReportLoaded loaded) restoring
                        |> Expect.all
                            [ update (Page.TabOpened "board") >> viewing >> Query.has [ id "card-c2" ]
                            , viewing
                                >> Query.find [ attribute (Html.Attributes.attribute "data-piece" "work-project") ]
                                >> Query.has [ attribute (Html.Attributes.attribute "data-state" "folded") ]
                            ]
            ]
        ]


{-| The event on the report box, which changes nothing when the box sends no
message.
-}
onReportBox : ( String, Encode.Value ) -> Page.Model -> Page.Model
onReportBox event m =
    TestPage.onBox "report-text" event m
        |> Result.map (\msg -> update msg m)
        |> Result.withDefault m


{-| What a keydown of Enter in the report box does: the text filing would store,
and the box's text. An Enter the box sends nothing for is the browser's: it adds
a new line to the text.
-}
enterInReportBox : Bool -> Page.Model -> { filed : Maybe String, box : Maybe String }
enterInReportBox shift m =
    let
        boxOf : Page.Model -> Maybe String
        boxOf =
            .reporter >> .reporter >> Maybe.map .text
    in
    case TestPage.onBox "report-text" (TestPage.keyDown "Enter" shift) m of
        Ok (Page.ReporterMsg Reporter.ReportSubmitted) ->
            { filed =
                TestPage.reportStoreFor m (Page.ReporterMsg (Reporter.ReportScrolled { x = 0, y = 0 }))
                    |> List.head
                    |> Maybe.andThen (Decode.decodeValue (Decode.at [ "put", "text" ] Decode.string) >> Result.toMaybe)
            , box = boxOf m
            }

        _ ->
            { filed = Nothing
            , box = boxOf (onReportBox (Event.input (Maybe.withDefault "" (boxOf m) ++ "\n")) m)
            }


type alias HistoryRow =
    { name : String
    , sent : List Page.Msg
    , kept : List String
    }


historyRow : HistoryRow -> Test
historyRow row =
    test row.name <|
        \_ ->
            apply row.sent fresh
                |> Page.messages
                |> Expect.equal row.kept


historyRows : List HistoryRow
historyRows =
    [ { name = "a fresh page has recorded nothing"
      , sent = []
      , kept = []
      }
    , { name = "every step is recorded by name, the reporter's and failed polls included, oldest first"
      , sent =
            [ Page.Started
            , load 1
            , load 2
            , failedLoad
            , Page.ReporterMsg Reporter.ReportOpened
            , Page.ReporterMsg (Reporter.ReportTyped "x")
            , Page.HeldShiftMsg (HeldShift.ShiftPressed "report")
            , Page.HeldShiftMsg (HeldShift.ShiftReleased "report")
            , Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True)
            , Page.ThreadsMsg (Threads.CardFocused "c1")
            , Page.ReporterMsg (Reporter.ReportReplied "page-1:1" (UnsentReports.Filed "r1"))
            , Page.NoOp
            ]
      , kept =
            [ "Started"
            , "BoardLoaded"
            , "BoardLoaded"
            , "BoardLoaded"
            , "ReportOpened"
            , "ReportTyped"
            , "ShiftPressed"
            , "ShiftReleased"
            , "DetailToggled"
            , "CardFocused"
            , "ReportReplied"
            , "NoOp"
            ]
      }
    , { name = "Tick, BoardUnchanged, ReplyTimed and ReportDraggedOver are left out while the messages around them stay"
      , sent =
            [ Page.Started
            , load 1
            , Page.SnapshotReadsMsg SnapshotReads.Tick
            , Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged
            , Page.SnapshotReadsMsg (SnapshotReads.ReplyTimed (Time.millisToPosix 1))
            , Page.SnapshotReadsMsg SnapshotReads.Tick
            , Page.SnapshotReadsMsg SnapshotReads.BoardUnchanged
            , Page.ReporterMsg Reporter.ReportDraggedOver
            , Page.ReporterMsg Reporter.ReportDraggedOver
            , Page.ReporterMsg (Reporter.ReportTyped "x")
            , load 2
            ]
      , kept = [ "Started", "BoardLoaded", "ReportTyped", "BoardLoaded" ]
      }
    , { name = "an empty board and a twentieth board load drop nothing"
      , sent = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True) :: List.map load (List.range 1 20) ++ [ emptyLoad ]
      , kept = "DetailToggled" :: List.repeat 21 "BoardLoaded"
      }
    , { name = "fifty letters typed in one card's field and five in another's are one step"
      , sent = lettersIn "c1" 50 ++ lettersIn "c2" 5
      , kept = [ "TypedChanged" ]
      }
    , { name = "typing, a press on Use and typing in another card are three steps"
      , sent = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "8"), Page.ThreadsMsg (Threads.TypedUsed "c1"), Page.ThreadsMsg (Threads.TypedChanged "c2" "d") ]
      , kept = [ "TypedChanged", "TypedUsed", "TypedChanged" ]
      }
    , { name = "a detail opened and 600 letters typed in one field are two steps"
      , sent = Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True) :: lettersIn "c1" 600
      , kept = [ "DetailToggled", "TypedChanged" ]
      }
    , { name = "typing in two message boxes is one step"
      , sent = [ Page.WorkSectionMsg (WorkSection.MessageTyped "s1" "g"), Page.WorkSectionMsg (WorkSection.MessageTyped "s2" "n") ]
      , kept = [ "MessageTyped" ]
      }
    , { name = "a run of report text is one step"
      , sent = [ Page.ReporterMsg (Reporter.ReportTyped "s"), Page.ReporterMsg (Reporter.ReportTyped "sl") ]
      , kept = [ "ReportTyped" ]
      }
    , { name = "a run of typing a start's prompt is one step"
      , sent = [ Page.StartFormMsg (StartForm.StartPromptTyped "f"), Page.StartFormMsg (StartForm.StartPromptTyped "fi") ]
      , kept = [ "StartPromptTyped" ]
      }
    , { name = "a run of typing the backlog's labels is one step"
      , sent = [ Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "u"), Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "ui") ]
      , kept = [ "BacklogLabelsTyped" ]
      }
    , { name = "a run of typing in the rename box is one step"
      , sent = [ Page.RenameMsg (Rename.RenameTyped "a"), Page.RenameMsg (Rename.RenameTyped "ab") ]
      , kept = [ "RenameTyped" ]
      }
    , { name = "typing in two kinds of field is two steps"
      , sent = [ Page.ThreadsMsg (Threads.TypedChanged "c1" "8"), Page.ReporterMsg (Reporter.ReportTyped "8") ]
      , kept = [ "TypedChanged", "ReportTyped" ]
      }
    , { name = "a step left out of the history does not part a run of typing"
      , sent = [ typed 1, Page.SnapshotReadsMsg SnapshotReads.Tick, typed 2 ]
      , kept = [ "TypedChanged" ]
      }
    ]


{-| The card's field as each of this many letters is typed.
-}
lettersIn : String -> Int -> List Page.Msg
lettersIn card count =
    List.range 1 count
        |> List.map (\n -> Page.ThreadsMsg (Threads.TypedChanged card (String.repeat n "a")))


{-| The nth whole-snapshot load, which draws card c1.
-}
load : Int -> Page.Msg
load n =
    TestPage.boardLoadedWith (Just ("B" ++ String.fromInt n)) (Ok Fixtures.board)


typed : Int -> Page.Msg
typed n =
    Page.ThreadsMsg (Threads.TypedChanged "c1" ("T" ++ String.fromInt n))


emptyLoad : Page.Msg
emptyLoad =
    TestPage.boardLoadedWith (Just "E1") (Ok emptyBoard)


failedLoad : Page.Msg
failedLoad =
    TestPage.boardLoadedWith Nothing (Err Http.NetworkError)


{-| The names in the page a report filed from this one holds.
-}
listed : Page.Model -> Result Decode.Error (List String)
listed =
    TestPage.filedPage { x = 0, y = 0 }
        >> Decode.decodeValue (Decode.field "messages" (Decode.list (Decode.field "type" Decode.string)))


{-| The report filed from this page, as read back.
-}
reportOf : Page.Model -> Result String Page.Report
reportOf model =
    TestPage.filedPage { x = 0, y = 0 } model
        |> Decode.decodeValue Page.reportDecoder
        |> Result.mapError Decode.errorToString


{-| A report's page as docket kept it before pages saved their state: a snapshot
drawing c1 and the typing on it.
-}
tooOld : Result String Page.Report
tooOld =
    Page.reportResult "r1"
        (Http.GoodStatus_ metadata200
            (Encode.encode 0
                (Encode.object
                    [ ( "messages"
                      , Encode.list identity
                            [ Encode.object [ ( "type", Encode.string "BoardLoaded" ), ( "board", Snapshot.encode Fixtures.board ) ]
                            , oldTyped "Ledger"
                            ]
                      )
                    , ( "scroll", Encode.object [ ( "x", Encode.float 0 ), ( "y", Encode.float 0 ) ] )
                    ]
                )
            )
        )


{-| A typing message as a report held it with what was typed.
-}
oldTyped : String -> Encode.Value
oldTyped text =
    Encode.object [ ( "type", Encode.string "TypedChanged" ), ( "card", Encode.string "c1" ), ( "text", Encode.string text ) ]


{-| A fresh page's saved state with these fields beside its own.
-}
savedWith : List ( String, Encode.Value ) -> Encode.Value
savedWith fields =
    Page.encodeModel fresh
        |> Decode.decodeValue (Decode.keyValuePairs Decode.value)
        |> Result.withDefault []
        |> (\own -> Encode.object (own ++ fields))


{-| Each of these fields of an object, with its value as JSON text.
-}
fieldsNamed : List String -> Decode.Decoder (List ( String, String ))
fieldsNamed =
    List.foldr
        (\name -> Decode.map2 (::) (Decode.map (Encode.encode 0 >> Tuple.pair name) (Decode.field name Decode.value)))
        (Decode.succeed [])


{-| The Backlog section's six fields as a saved state holds them.
-}
savedBacklogTab : List ( String, Encode.Value )
savedBacklogTab =
    let
        item : String -> String -> Encode.Value
        item id title =
            Encode.object
                [ ( "id", Encode.string id )
                , ( "title", Encode.string title )
                , ( "status", Encode.string "open" )
                , ( "priority", Encode.int 2 )
                , ( "type", Encode.string "task" )
                , ( "labels", Encode.list Encode.string [ "cart" ] )
                , ( "ready", Encode.bool True )
                ]

        project : String -> String -> List Encode.Value -> Encode.Value
        project folder name beads =
            Encode.object
                [ ( "project", Encode.string folder )
                , ( "name", Encode.string name )
                , ( "beads", Encode.list identity beads )
                , ( "startAs", Encode.string name )
                ]

        ref : String -> String -> Encode.Value
        ref folder id =
            Encode.object [ ( "project", Encode.string folder ), ( "id", Encode.string id ) ]
    in
    [ ( "backlog"
      , Encode.object
            [ ( "seq", Encode.int 3 )
            , ( "workspace", Encode.string "/work" )
            , ( "projects"
              , Encode.list identity
                    [ project "/work/shop" "shop" [ item "sh-1" "Ship the cart", item "sh-2" "Price the cart" ]
                    , project "/work/blog" "blog" [ item "bl-1" "Link the cart" ]
                    ]
              )
            , ( "reportBeads", Encode.list identity [] )
            ]
      )
    , ( "focusedBead", ref "/work/shop" "sh-1" )
    , ( "choosing", ref "/work/shop" "sh-2" )
    , ( "ticked", Encode.list identity [ ref "/work/shop" "sh-1" ] )
    , ( "foldedBacklogProjects", Encode.list Encode.string [ "/work/blog" ] )
    , ( "backlogLabels", Encode.string "cart" )
    ]


restoring : Page.Model
restoring =
    Main.init { flags | page = "page-1", report = Just "r1" } |> Tuple.first


withTypedAndDetail : Page.Model
withTypedAndDetail =
    fresh
        |> update (TestPage.boardLoaded { emptyBoard | seq = 1, sessions = [ Fixtures.session [ cardWithDetail ] ] })
        |> update (Page.ThreadsMsg (Threads.DetailToggled "c1" "Today" True))
        |> update (Page.ThreadsMsg (Threads.TypedChanged "c1" "maybe 80"))


keydown : String -> Bool -> ( String, Encode.Value )
keydown k shift =
    Event.custom "keydown"
        (Encode.object [ ( "key", Encode.string k ), ( "shiftKey", Encode.bool shift ) ])


key : String -> String -> Bool -> Result Decode.Error Page.Msg
key k tagName editable =
    Decode.decodeValue (PageKeys.keyDecoder fresh)
        (Encode.object
            [ ( "key", Encode.string k )
            , ( "target"
              , Encode.object
                    [ ( "tagName", Encode.string tagName )
                    , ( "isContentEditable", Encode.bool editable )
                    ]
              )
            ]
        )


type alias Mods =
    { shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }


noMods : Mods
noMods =
    { shift = False, ctrl = False, alt = False, meta = False }


keyWith : String -> String -> String -> Bool -> Mods -> Result Decode.Error Page.Msg
keyWith k code tagName editable mods =
    Decode.decodeValue (PageKeys.keyDecoder fresh)
        (Encode.object
            [ ( "key", Encode.string k )
            , ( "code", Encode.string code )
            , ( "shiftKey", Encode.bool mods.shift )
            , ( "ctrlKey", Encode.bool mods.ctrl )
            , ( "altKey", Encode.bool mods.alt )
            , ( "metaKey", Encode.bool mods.meta )
            , ( "target"
              , Encode.object
                    [ ( "tagName", Encode.string tagName )
                    , ( "isContentEditable", Encode.bool editable )
                    ]
              )
            ]
        )


metadata404 : Http.Metadata
metadata404 =
    { url = "/api/reports/r9", statusCode = 404, statusText = "Not Found", headers = Dict.empty }


metadata200 : Http.Metadata
metadata200 =
    { url = "/api/reports/r1", statusCode = 200, statusText = "OK", headers = Dict.empty }


sentCard : Snapshot.Card
sentCard =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | status = Snapshot.Sent, answer = "8080" }


openCard : Snapshot.Card
openCard =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = "c2" }


shopBoard : Int -> List Snapshot.Card -> Snapshot.Snapshot
shopBoard seq cards =
    { emptyBoard | seq = seq, units = [ shopUnit ], sessions = [ Fixtures.session cards ] }


shopUnit : Snapshot.Unit
shopUnit =
    { emptyUnit
        | unit = "sh-1"
        , project = "shop"
        , title = "Checkout"
        , step = ""
    }


boardJson : String
boardJson =
    """{"whole":true,"seq":1,"sessions":[{"session":"s1","project":"/work/p","cards":[{"id":"c1","source":"story-1","question":"Which port?","options":["8080","9090"],"blocks":"the server story; the docs carry on","recommendation":"Use 8080","why":"It is free on every machine.","details":[{"title":"Today","body":"We use 4747."}],"status":"open","answer":""}]}]}"""


{-| The reply that carries changes: one new card, at seq 2.
-}
changesJson : String
changesJson =
    """{"seq":2,"units":[],"prefixes":[],"sessions":[{"session":"s1","project":"/work/p","cards":[{"id":"c2","source":"story-1","question":"Which host?","options":["a","b"],"briefing":"b","recommendation":"a","why":"w","details":[],"status":"open","answer":""}]}]}"""


changes : Snapshot.Snapshot
changes =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { emptyBoard
        | seq = 2
        , sessions =
            [ Fixtures.session
                [ { card
                    | id = "c2"
                    , question = "Which host?"
                    , options = [ "a", "b" ]
                    , briefing = "b"
                    , briefingDoc = RichText.fromText "b"
                    , recommendation = "a"
                    , why = "w"
                    , whyDoc = RichText.fromText "w"
                  }
                ]
            ]
    }


keyIn : Page.Model -> Encode.Value -> Result Decode.Error Page.Msg
keyIn m json =
    Decode.decodeValue (PageKeys.keyDecoder m) json


keyJson : String -> String -> Bool -> Mods -> Bool -> Encode.Value
keyJson k tagName editable mods isRepeat =
    Encode.object
        [ ( "key", Encode.string k )
        , ( "shiftKey", Encode.bool mods.shift )
        , ( "ctrlKey", Encode.bool mods.ctrl )
        , ( "altKey", Encode.bool mods.alt )
        , ( "metaKey", Encode.bool mods.meta )
        , ( "repeat", Encode.bool isRepeat )
        , ( "target"
          , Encode.object
                [ ( "tagName", Encode.string tagName )
                , ( "isContentEditable", Encode.bool editable )
                ]
          )
        ]


keyJsonCode : String -> String -> String -> Bool -> Mods -> Encode.Value
keyJsonCode k code tagName editable mods =
    Encode.object
        [ ( "key", Encode.string k )
        , ( "code", Encode.string code )
        , ( "shiftKey", Encode.bool mods.shift )
        , ( "ctrlKey", Encode.bool mods.ctrl )
        , ( "altKey", Encode.bool mods.alt )
        , ( "metaKey", Encode.bool mods.meta )
        , ( "target"
          , Encode.object
                [ ( "tagName", Encode.string tagName )
                , ( "isContentEditable", Encode.bool editable )
                ]
          )
        ]


focusedBoard : Page.Model
focusedBoard =
    fresh
        |> update (TestPage.boardLoaded Fixtures.board)
        |> update (Page.ThreadsMsg (Threads.CardFocused "c1"))


typingBoard : Page.Model
typingBoard =
    focusedBoard |> update (Page.ThreadsMsg (Threads.FieldFocused "c1"))


typingWithReporter : Page.Model
typingWithReporter =
    typingBoard |> update (Page.ReporterMsg Reporter.ReportOpened)
