module Sessions.StartFormTest exposing (suite)

{-| The button and its form, the start posted, its wait for docket apart from the
threads' changes, and docket's answer.
-}

import Backlog.BacklogSection as BacklogSection
import Browser.Events
import Connection.Requests as Requests
import Connection.SnapshotReads as SnapshotReads
import Dict exposing (Dict)
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.KeyList as KeyList
import Page.Modals as Modals
import Page.Page as Page
import Page.PageKeys as PageKeys
import Reports.Reporter as Reporter
import Sessions.StartFixtures exposing (Post, body, buttonMarked, buttonUnmarked, choices, editableWith, failed, filled, form, formTick, frozen, landed, listed, listedIn, prompt, refusal, refused, selected, sentTick, start, startPost, starts, tickAlpha, tickDirenv, ticksToStart, toggleAdvanced, unreachable, valued, writesOf)
import Sessions.StartForm as StartForm
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, checked, class, containing, disabled, exactText, id, tag, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)
import Threads.Threads as Threads


suite : Test
suite =
    describe "StartForm"
        [ theForm
        , theKey
        , theMode
        , posting
        , withoutDirenv
        , waiting
        , hiding
        , replies
        ]


theForm : Test
theForm =
    describe "the button and the form"
        [ test "the page has the button and no form until it is pressed" <|
            \_ ->
                viewing start
                    |> Expect.all
                        [ Query.find [ id "start-button" ]
                            >> Expect.all
                                [ Query.has [ text "Start a session" ]
                                , Query.find [ class "k" ] >> Query.has [ exactText "S-n" ]
                                ]
                        , Query.hasNot [ id "start-box" ]
                        , buttonUnmarked
                        ]
        , test "pressing the button produces StartOpened" <|
            \_ ->
                viewing start
                    |> Query.find [ id "start-button" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.StartFormMsg StartForm.StartOpened)
        , test "opening the form asks docket for the projects" <|
            \_ ->
                Main.requestsFor start (Page.StartFormMsg StartForm.StartOpened)
                    |> List.map (\r -> ( ( r.method, r.url ), ( r.headers, r.body ) ))
                    |> Expect.equal [ ( ( "GET", "/api/projects" ), ( [ ( "Docket-Page", "page-1" ) ], Nothing ) ) ]
        , test "after a reply with no mode, the form offers the projects as listed, both modes with neither chosen, and an empty first prompt" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartOpened, listed ] start
                    |> form
                    |> Expect.all
                        [ choices "start-project"
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ valued "docket" ]
                                , Query.index 1 >> Query.has [ valued "shop" ]
                                , Query.each (Query.hasNot [ checked True ])
                                ]
                        , choices "start-mode"
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ valued "auto" ]
                                , Query.index 1 >> Query.has [ valued "bypassPermissions" ]
                                , Query.each (Query.hasNot [ checked True ])
                                ]
                        , Query.has [ exactText "docket" ]
                        , Query.has [ exactText "shop" ]
                        , Query.has [ exactText "auto" ]
                        , Query.has [ exactText "bypassPermissions" ]
                        , Query.find [ tag "textarea", id "start-prompt" ]
                            >> Query.has [ attribute (Html.Attributes.attribute "aria-label" "First prompt"), valued "" ]
                        , Query.find [ id "start-submit" ] >> Expect.all [ Query.has [ exactText "Start" ], Query.hasNot [ disabled True ] ]
                        , Query.has [ id "start-close" ]
                        , Query.hasNot [ dataPart "unsent" ]
                        , Query.hasNot [ dataPart "refused" ]
                        ]
        , test "an editable form whose projects cannot be fetched says why where they would be" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartOpened, unreachable ] start
                    |> form
                    |> Query.find [ tag "fieldset", containing [ exactText "Project" ] ]
                    |> Query.has [ class "refused", exactText "Cannot reach the server" ]
        , test "the form shows what was chosen and typed" <|
            \_ ->
                form filled
                    |> Expect.all
                        [ Query.find [ valued "docket" ] >> Query.has [ checked True ]
                        , Query.find [ valued "auto" ] >> Query.has [ checked True ]
                        , Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                        ]
        , describe "a control of the form produces its message"
            (List.map
                (\( name, control, ( event, msg ) ) ->
                    test name <|
                        \_ ->
                            form (apply [ toggleAdvanced ] filled)
                                |> Query.find control
                                |> Event.simulate event
                                |> Event.expect msg
                )
                [ ( "a project", [ valued "shop" ], ( Event.click, Page.StartFormMsg (StartForm.StartProjectPicked "shop") ) )
                , ( "a mode", [ valued "bypassPermissions" ], ( Event.click, Page.StartFormMsg (StartForm.StartModePicked "bypassPermissions") ) )
                , ( "the first prompt", [ id "start-prompt" ], ( Event.input "fix it", Page.StartFormMsg (StartForm.StartPromptTyped "fix it") ) )
                , ( "Advanced", [ id "start-advanced" ], ( Event.click, toggleAdvanced ) )
                , ( "the tick", [ attribute (Html.Attributes.type_ "checkbox") ], ( Event.check True, Page.StartFormMsg (StartForm.StartWithoutDirenvPicked True) ) )
                , ( "Start", [ id "start-submit" ], ( Event.click, Page.StartFormMsg StartForm.StartSubmitted ) )
                , ( "close", [ id "start-close" ], ( Event.click, Page.StartFormMsg StartForm.StartClosed ) )
                ]
            )
        , describe "closing a form not yet submitted keeps what it holds and marks nothing"
            (List.map
                (\( name, close ) ->
                    test name <|
                        \_ ->
                            apply [ close ] filled
                                |> Expect.all
                                    [ viewing >> Query.hasNot [ id "start-box" ]
                                    , viewing >> buttonUnmarked
                                    , apply [ Page.StartFormMsg StartForm.StartOpened ] >> form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                    ]
                )
                [ ( "with Esc", Page.EscapePressed ), ( "with its close button", Page.StartFormMsg StartForm.StartClosed ) ]
            )
        , test "with the Report window open too, Esc hides the form and keeps its text, and only the next Esc closes the window" <|
            \_ ->
                apply [ Page.ReporterMsg Reporter.ReportOpened, Page.ReporterMsg (Reporter.ReportTyped "too small") ] filled
                    |> Expect.all
                        [ apply [ Page.EscapePressed ]
                            >> Expect.all
                                [ viewing >> Query.hasNot [ id "start-box" ]
                                , viewing >> Query.find [ id "report-text" ] >> Query.has [ valued "too small" ]
                                , apply [ Page.StartFormMsg StartForm.StartOpened ] >> form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                ]
                        , apply [ Page.EscapePressed, Page.EscapePressed ] >> viewing >> Query.hasNot [ id "report-box" ]
                        ]
        , test "with a file open under the form, Esc hides the form and leaves the file panel, and only the next Esc closes it" <|
            \_ ->
                apply [ Page.ModalsMsg (Modals.FileOpened "s1" "web/cart.go" Nothing) ] filled
                    |> Expect.all
                        [ viewing >> Query.has [ id "start-box" ]
                        , apply [ Page.EscapePressed ]
                            >> Expect.all
                                [ viewing >> Query.hasNot [ id "start-box" ]
                                , viewing >> Query.findAll [ dataPiece "file-panel" ] >> Query.count (Expect.equal 1)
                                ]
                        , apply [ Page.EscapePressed, Page.EscapePressed ] >> viewing >> Query.findAll [ dataPiece "file-panel" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "the form coming or going ahead of the lanes leaves the page's other parts in their places, with c1 focused"
            (List.map
                (\( name, msgs, last ) ->
                    test name <|
                        \_ ->
                            apply (Page.ThreadsMsg (Threads.CardFocused "c1") :: msgs) start
                                |> viewing
                                |> Expect.all
                                    [ Query.has [ id "card-c1" ]
                                    , Query.children []
                                        >> Query.index 0
                                        >> TestQuery.childrenAre [ TestQuery.Empty, TestQuery.Empty, TestQuery.Empty, TestQuery.Empty, TestQuery.Empty, last, TestQuery.Empty ]
                                    , Query.find [ id "bar" ]
                                        >> TestQuery.childrenAre
                                            [ TestQuery.Holds (tag "h1")
                                            , TestQuery.Holds (dataPiece "tabs")
                                            , TestQuery.Holds (dataPart "keys-hint")
                                            , TestQuery.Holds (id "start-button")
                                            , TestQuery.Holds (id "report-button")
                                            , TestQuery.Holds (dataPiece "reports-button")
                                            ]
                                    ]
                )
                [ ( "an opened form stands under the bar with its buttons, ahead of the reports list's place", [ Page.StartFormMsg StartForm.StartOpened, listed ], TestQuery.Holds (id "start-box") )
                , ( "a closed form leaves an empty node", [ Page.StartFormMsg StartForm.StartOpened, listed, Page.StartFormMsg StartForm.StartClosed ], TestQuery.Empty )
                ]
            )
        , test "with the key list open over the form, Esc closes the list and leaves the form with its text, and only the next Esc hides the form" <|
            \_ ->
                apply [ Page.KeyListMsg KeyList.KeyListToggled ] filled
                    |> Expect.all
                        [ apply [ Page.EscapePressed ]
                            >> Expect.all
                                [ viewing >> Query.hasNot [ dataPiece "key-list" ]
                                , form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                ]
                        , apply [ Page.EscapePressed, Page.EscapePressed ] >> viewing >> Query.hasNot [ id "start-box" ]
                        ]
        , describe "with a bead open over the form, closing the bead leaves the form with its text"
            (List.map
                (\( name, close ) ->
                    test name <|
                        \_ ->
                            apply [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop"), close ] filled
                                |> Expect.all
                                    [ viewing >> Query.hasNot [ dataPiece "bead-panel" ]
                                    , form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                    ]
                )
                [ ( "with Esc", Page.EscapePressed )

                -- The shell reports a click outside the bead modal, the form
                -- included, as BeadClosed.
                , ( "with a click in the form", Page.ModalsMsg Modals.BeadClosed )
                ]
            )
        , test "the open form keeps what was chosen and typed through a switch to the Backlog tab and back" <|
            \_ ->
                let
                    holdsIt : Page.Model -> Expectation
                    holdsIt =
                        form
                            >> Expect.all
                                [ Query.find [ valued "docket" ] >> Query.has [ checked True ]
                                , Query.find [ valued "auto" ] >> Query.has [ checked True ]
                                , Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                ]
                in
                filled
                    |> Expect.all
                        [ apply [ Page.TabOpened "backlog" ] >> holdsIt
                        , apply [ Page.TabOpened "backlog", Page.TabOpened "board" ] >> holdsIt
                        ]
        , describe "a card key on a control of the form, in the open fold or not, does nothing"
            (List.map
                (\( name, tagName, controlId ) ->
                    test name <|
                        \_ ->
                            let
                                opened : Page.Model
                                opened =
                                    apply [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.StartFormMsg StartForm.StartOpened, listed, toggleAdvanced ] start

                                onTheControl : Encode.Value
                                onTheControl =
                                    Encode.object
                                        [ ( "key", Encode.string "u" )
                                        , ( "target"
                                          , Encode.object
                                                [ ( "tagName", Encode.string tagName )
                                                , ( "type", Encode.string "checkbox" )
                                                , ( "id", Encode.string controlId )
                                                , ( "isContentEditable", Encode.bool False )
                                                ]
                                          )
                                        ]
                            in
                            opened
                                |> Expect.all
                                    [ form >> Query.has [ id controlId ]
                                    , \m ->
                                        Decode.decodeValue (PageKeys.cardKeyDecoder m) onTheControl
                                            |> Result.toMaybe
                                            |> Expect.equal Nothing
                                    ]
                )
                [ ( "the tick Start without direnv", "INPUT", "start-without-direnv" )
                , ( "the button Advanced", "BUTTON", "start-advanced" )
                ]
            )
        , describe "a card key typed in the form does nothing"
            (List.map
                (\( name, key, tagName ) ->
                    test name <|
                        \_ ->
                            apply [ Page.ThreadsMsg (Threads.CardFocused "c1"), Page.StartFormMsg StartForm.StartOpened, listed ] start
                                |> (\m -> Decode.decodeValue (PageKeys.cardKeyDecoder m) (keyIn key tagName))
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                )
                [ ( "a letter in the first prompt", "a", "TEXTAREA" ), ( "u on a choice", "u", "INPUT" ) ]
            )
        ]


theMode : Test
theMode =
    describe "the mode docket names with the projects"
        [ test "is chosen on a form opened with none, and is sent with a start the owner picks no mode for" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartOpened, listedIn "bypassPermissions", Page.StartFormMsg (StartForm.StartProjectPicked "shop"), Page.StartFormMsg (StartForm.StartPromptTyped "fix it") ] start
                    |> Expect.all
                        [ modeChosen "bypassPermissions"
                        , \m ->
                            starts m (Page.StartFormMsg StartForm.StartSubmitted)
                                |> List.map .body
                                |> Expect.equal [ sentBody "shop" "bypassPermissions" "fix it" ]
                        ]
        , describe "leaves the mode the owner picked"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs start
                                |> modeChosen "auto"
                )
                [ ( "picked before the reply comes"
                  , [ Page.StartFormMsg StartForm.StartOpened, Page.StartFormMsg (StartForm.StartModePicked "auto"), listedIn "bypassPermissions" ]
                  )
                , ( "picked, on a form closed and opened again"
                  , [ Page.StartFormMsg StartForm.StartOpened, listedIn "bypassPermissions", Page.StartFormMsg (StartForm.StartModePicked "auto"), Page.StartFormMsg StartForm.StartClosed, Page.StartFormMsg StartForm.StartOpened, listedIn "bypassPermissions" ]
                  )
                ]
            )
        , test "is chosen again on the form opened after a start docket took with another mode" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, landed, Page.StartFormMsg StartForm.StartOpened, listedIn "bypassPermissions" ] filled
                    |> modeChosen "bypassPermissions"
        , test "does not replace the mode of a refused start that comes back to the form" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, refused, listedIn "bypassPermissions" ] filled
                    |> modeChosen "auto"
        , test "is not put on a start already sent with no mode, which is sent again as it was" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartOpened, listed, Page.StartFormMsg (StartForm.StartProjectPicked "shop"), Page.StartFormMsg (StartForm.StartPromptTyped "fix it"), Page.StartFormMsg StartForm.StartSubmitted, listedIn "bypassPermissions" ] start
                    |> Expect.all
                        [ neitherModeChosen
                        , apply [ failed ] >> ticksToStart >> Tuple.second >> List.map .body >> Expect.equal [ sentBody "shop" "" "fix it" ]
                        ]
        , test "is not there when the projects cannot be fetched, so neither mode is chosen" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartOpened, unreachable ] start
                    |> neitherModeChosen
        ]


posting : Test
posting =
    describe "submitting"
        [ test "posts the project, mode and first prompt with the page and change ids" <|
            \_ ->
                starts filled (Page.StartFormMsg StartForm.StartSubmitted)
                    |> Expect.equal [ startPost "page-1" "page-1:s1" prompt ]
        , test "posts a blank first prompt as it is, for docket to say what is missing" <|
            \_ ->
                starts (apply [ Page.StartFormMsg (StartForm.StartPromptTyped "  ") ] filled) (Page.StartFormMsg StartForm.StartSubmitted)
                    |> Expect.equal [ startPost "page-1" "page-1:s1" "  " ]
        , test "stores the start, apart from the changes, under its change id" <|
            \_ ->
                writesOf (Page.StartFormMsg StartForm.StartSubmitted) filled
                    |> Expect.equal [ "add page-1:s1" ]
        , test "leaves the form open, frozen with its text and marked not sent yet" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted ] filled
                    |> Expect.all [ frozen, viewing >> buttonUnmarked ]
        , test "posts the start at once while a pick is still out" <|
            \_ ->
                starts (apply [ pick ] filled) (Page.StartFormMsg StartForm.StartSubmitted)
                    |> Expect.equal [ startPost "page-1" "page-1:s1" prompt ]
        , test "a second start after a confirmed one has its own change id" <|
            \_ ->
                starts (apply [ Page.StartFormMsg StartForm.StartSubmitted, landed, Page.StartFormMsg StartForm.StartOpened, listed, Page.StartFormMsg (StartForm.StartProjectPicked "docket"), Page.StartFormMsg (StartForm.StartModePicked "auto"), Page.StartFormMsg (StartForm.StartPromptTyped prompt) ] filled) (Page.StartFormMsg StartForm.StartSubmitted)
                    |> Expect.equal [ startPost "page-1" "page-1:s2" prompt ]
        ]


waiting : Test
waiting =
    describe "a start docket has not confirmed"
        [ describe "a repeated submit posts and stores nothing"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs filled
                                |> Expect.all
                                    [ \m -> Main.requestsFor m (Page.StartFormMsg StartForm.StartSubmitted) |> Expect.equal []
                                    , writesOf (Page.StartFormMsg StartForm.StartSubmitted) >> Expect.equal []
                                    ]
                )
                [ ( "while the start is out", [ Page.StartFormMsg StartForm.StartSubmitted ] )
                , ( "while it waits to be sent again", [ Page.StartFormMsg StartForm.StartSubmitted, failed ] )
                ]
            )
        , test "a failed attempt is not sent again at once and leaves the start stored and the form frozen" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted ] filled
                    |> Expect.all
                        [ \m -> Main.requestsFor m failed |> Expect.equal []
                        , writesOf failed >> Expect.equal []
                        , apply [ failed ] >> frozen
                        ]
        , test "is sent again with the same change id after 1, 2, 4, 8, 10 and 10 s" <|
            \_ ->
                retriesAlong 6 (apply [ Page.StartFormMsg StartForm.StartSubmitted ] filled)
                    |> Expect.equal
                        (List.map (\wait -> ( wait, [ startPost "page-1" "page-1:s1" prompt ] )) [ 1, 2, 4, 8, 10, 10 ])
        , describe "a pick on a thread is sent at once and lands"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs filled
                                |> Expect.all
                                    [ \m -> Main.requestsFor m pick |> Expect.equal [ Requests.answerRequest "page-1" "page-1:1" "c1" "8080" ]
                                    , apply [ pick ] >> writesOf pickLanded >> Expect.equal [ "remove page-1:1" ]
                                    , apply [ pick, pickLanded ] >> viewing >> cardUnmarked "c1"
                                    , apply [ pick, pickLanded ] >> frozen
                                    ]
                )
                [ ( "while the start is out", [ Page.StartFormMsg StartForm.StartSubmitted ] )
                , ( "while the start waits to be sent again", [ Page.StartFormMsg StartForm.StartSubmitted, failed ] )
                ]
            )
        , test "stays on its frozen form through a switch to the Backlog tab and back, and is still sent" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, Page.TabOpened "backlog" ] filled
                    |> Expect.all
                        [ frozen
                        , apply [ Page.TabOpened "board" ] >> frozen
                        , apply [ failed ] >> ticksToStart >> Expect.equal ( 1, [ startPost "page-1" "page-1:s1" prompt ] )
                        ]
        , test "u does not take it back" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted ] filled
                    |> Expect.all
                        [ \m -> Main.requestsFor m (Page.ThreadsMsg Threads.UndoKeyed) |> Expect.equal []
                        , writesOf (Page.ThreadsMsg Threads.UndoKeyed) >> Expect.equal []
                        , apply [ Page.ThreadsMsg Threads.UndoKeyed ] >> frozen
                        , apply [ Page.ThreadsMsg Threads.UndoKeyed, failed ] >> ticksToStart >> Expect.equal ( 1, [ startPost "page-1" "page-1:s1" prompt ] )
                        ]
        ]


hiding : Test
hiding =
    describe "hiding a waiting form"
        [ describe "hides it, marks the button and goes on sending the start"
            (List.map
                (\( name, close ) ->
                    test name <|
                        \_ ->
                            apply [ Page.StartFormMsg StartForm.StartSubmitted ] filled
                                |> Expect.all
                                    [ apply [ close ] >> viewing >> Query.hasNot [ id "start-box" ]
                                    , apply [ close ] >> viewing >> buttonMarked
                                    , writesOf close >> Expect.equal []
                                    , apply [ close, failed ] >> ticksToStart >> Expect.equal ( 1, [ startPost "page-1" "page-1:s1" prompt ] )
                                    ]
                )
                [ ( "with Esc", Page.EscapePressed ), ( "with its close button", Page.StartFormMsg StartForm.StartClosed ) ]
            )
        , test "the button shows it again, still frozen, and drops its own mark" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, Page.EscapePressed, Page.StartFormMsg StartForm.StartOpened, listed ] filled
                    |> Expect.all [ frozen, viewing >> buttonUnmarked ]
        , describe "coming back to the page asks for the board alone and leaves the form shown or hidden"
            (List.map
                (\( name, msgs, forms ) ->
                    test name <|
                        \_ ->
                            apply msgs filled
                                |> Expect.all
                                    [ \m -> Main.requestsFor m comeBack |> Expect.equal [ Requests.boardRequest "page-1" Fixtures.board.seq Nothing ]
                                    , apply [ comeBack ] >> viewing >> Query.findAll [ id "start-box" ] >> Query.count (Expect.equal forms)
                                    ]
                )
                [ ( "with the start out and the form shown", [ Page.StartFormMsg StartForm.StartSubmitted ], 1 )
                , ( "with the start out and the form hidden", [ Page.StartFormMsg StartForm.StartSubmitted, Page.EscapePressed ], 0 )
                , ( "with the start waiting to be sent again and the form shown", [ Page.StartFormMsg StartForm.StartSubmitted, failed ], 1 )
                , ( "with the start waiting to be sent again and the form hidden", [ Page.StartFormMsg StartForm.StartSubmitted, failed, Page.EscapePressed ], 0 )
                ]
            )
        ]


replies : Test
replies =
    describe "docket's answer"
        [ describe "a confirmed start closes the form, unmarks the button and leaves storage"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs filled
                                |> Expect.all
                                    [ writesOf landed >> Expect.equal [ "remove page-1:s1" ]
                                    , apply [ landed ] >> viewing >> Query.hasNot [ id "start-box" ]
                                    , apply [ landed ] >> viewing >> buttonUnmarked
                                    ]
                )
                [ ( "with the form shown", [ Page.StartFormMsg StartForm.StartSubmitted ] )
                , ( "with the form hidden", [ Page.StartFormMsg StartForm.StartSubmitted, Page.EscapePressed ] )
                ]
            )
        , test "the form opened after a confirmed start is empty and editable" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, landed, Page.StartFormMsg StartForm.StartOpened, listed ] filled
                    |> form
                    |> Expect.all
                        [ choices "start-project"
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.each (Query.hasNot [ checked True ])
                                ]
                        , choices "start-mode"
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.each (Query.hasNot [ checked True ])
                                ]
                        , Query.find [ id "start-prompt" ] >> Expect.all [ Query.has [ valued "" ], Query.hasNot [ disabled True ] ]
                        , Query.hasNot [ dataPart "unsent" ]
                        ]
        , describe "a refusal shows on the form with its text, editable again, and is not sent again"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs filled
                                |> Expect.all
                                    [ writesOf refused >> Expect.equal [ "remove page-1:s1" ]
                                    , apply [ refused ] >> editableWith refusal
                                    , apply [ refused ] >> viewing >> buttonUnmarked
                                    , apply [ refused ] >> ticksToStart >> Tuple.second >> Expect.equal []
                                    ]
                )
                [ ( "with the form shown", [ Page.StartFormMsg StartForm.StartSubmitted ] )
                , ( "opening a hidden form", [ Page.StartFormMsg StartForm.StartSubmitted, Page.EscapePressed ] )
                , ( "answering a later try, the first unanswered", [ Page.StartFormMsg StartForm.StartSubmitted, failed, Page.RetryTicked ] )
                ]
            )
        , test "a refused start edited and submitted again posts the new text and drops the refusal" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, refused, Page.StartFormMsg (StartForm.StartPromptTyped "try again") ] filled
                    |> Expect.all
                        [ \m -> starts m (Page.StartFormMsg StartForm.StartSubmitted) |> List.map .body |> Expect.equal [ Just (body "try again") ]
                        , apply [ Page.StartFormMsg StartForm.StartSubmitted ] >> form >> Expect.all [ Query.has [ id "start-box" ], Query.hasNot [ dataPart "refused" ] ]
                        ]
        ]



-- PAGES AND MESSAGES


comeBack : Page.Msg
comeBack =
    Page.SnapshotReadsMsg (SnapshotReads.VisibilityChanged Browser.Events.Visible)


pick : Page.Msg
pick =
    Page.ThreadsMsg (Threads.AnswerPressed "c1" "8080")


pickLanded : Page.Msg
pickLanded =
    TestPage.replyLanded "page-1:1" 2



-- REQUESTS AND STORAGE


{-| The body of a start with these.
-}
sentBody : String -> String -> String -> Maybe (Result Decode.Error (Dict String String))
sentBody project mode firstPrompt =
    Just (Ok (Dict.fromList [ ( "project", project ), ( "mode", mode ), ( "model", "sonnet" ), ( "prompt", firstPrompt ) ]))


{-| The waits and sends that follow each of this many failed attempts.
-}
retriesAlong : Int -> Page.Model -> List ( Int, List Post )
retriesAlong attempts model =
    List.range 1 attempts
        |> List.foldl (\_ -> retryOnce) ( model, [] )
        |> Tuple.second
        |> List.reverse


{-| Fails the attempt on its way and ticks up to the next send: the page that
sent it, and this wait and send ahead of the earlier ones.
-}
retryOnce : ( Page.Model, List ( Int, List Post ) ) -> ( Page.Model, List ( Int, List Post ) )
retryOnce ( model, earlier ) =
    let
        down : Page.Model
        down =
            apply [ failed ] model

        ( wait, sent ) =
            ticksToStart down
    in
    ( apply (List.repeat wait Page.RetryTicked) down, ( wait, sent ) :: earlier )



-- THE VIEW


modeChosen : String -> Page.Model -> Expectation
modeChosen mode =
    form >> Query.find [ valued mode ] >> Query.has [ checked True ]


neitherModeChosen : Page.Model -> Expectation
neitherModeChosen =
    form
        >> choices "start-mode"
        >> Expect.all
            [ Query.count (Expect.equal 2)
            , Query.each (Query.hasNot [ checked True ])
            ]


cardUnmarked : String -> Query.Single msg -> Expectation
cardUnmarked card =
    Query.find [ id ("card-" ++ card) ]
        >> Expect.all [ Query.has [ id ("card-" ++ card) ], Query.hasNot [ dataPart "unsent" ] ]


keyIn : String -> String -> Encode.Value
keyIn key tagName =
    Encode.object
        [ ( "key", Encode.string key )
        , ( "target"
          , Encode.object [ ( "tagName", Encode.string tagName ), ( "isContentEditable", Encode.bool False ) ]
          )
        ]


theKey : Test
theKey =
    describe "Shift+N"
        [ describe "opens the form in every section, and over the key list or a bead"
            (List.map
                (\( name, section ) ->
                    test name <|
                        \_ ->
                            apply section start
                                |> heard shiftN
                                |> Expect.equal [ Page.StartFormMsg StartForm.StartOpened ]
                )
                [ ( "on Threads", [] )
                , ( "on Work", [ Page.TabOpened "work" ] )
                , ( "on Backlog", [ Page.TabOpened "backlog" ] )
                , ( "on Feed", [ Page.TabOpened "feed" ] )
                , ( "with the key list open", [ Page.KeyListMsg KeyList.KeyListToggled ] )
                , ( "with a bead open", [ Page.ModalsMsg (Modals.BeadOpened "sh-12" "/work/shop") ] )
                ]
            )
        , describe "opens nothing"
            (List.map
                (\( name, event ) ->
                    test name <|
                        \_ ->
                            heard event start
                                |> Expect.equal []
                )
                [ ( "typed in a field, where it is a capital N", keydown { pressedN | tag = "TEXTAREA" } )
                , ( "held down", keydown { pressedN | repeat = True } )
                , ( "without Shift", keydown { pressedN | key = "n", shift = False } )
                , ( "with Ctrl", keydown { pressedN | ctrl = True } )
                , ( "with Alt", keydown { pressedN | alt = True } )
                , ( "with Meta", keydown { pressedN | meta = True } )
                ]
            )
        ]


type alias Pressed =
    { key : String, tag : String, shift : Bool, ctrl : Bool, alt : Bool, meta : Bool, repeat : Bool }


pressedN : Pressed
pressedN =
    { key = "N", tag = "BODY", shift = True, ctrl = False, alt = False, meta = False, repeat = False }


shiftN : Encode.Value
shiftN =
    keydown pressedN


keydown : Pressed -> Encode.Value
keydown pressed =
    Encode.object
        [ ( "key", Encode.string pressed.key )
        , ( "shiftKey", Encode.bool pressed.shift )
        , ( "ctrlKey", Encode.bool pressed.ctrl )
        , ( "altKey", Encode.bool pressed.alt )
        , ( "metaKey", Encode.bool pressed.meta )
        , ( "repeat", Encode.bool pressed.repeat )
        , ( "target", Encode.object [ ( "tagName", Encode.string pressed.tag ), ( "isContentEditable", Encode.bool False ) ] )
        ]


{-| The messages a keydown gives the page, from both of its key listeners.
-}
heard : Encode.Value -> Page.Model -> List Page.Msg
heard event model =
    List.filterMap (\decoder -> Decode.decodeValue (decoder model) event |> Result.toMaybe)
        [ PageKeys.keyDecoder, PageKeys.cardKeyDecoder ]


withoutDirenv : Test
withoutDirenv =
    describe "Start without direnv"
        [ describe "is out of sight on a newly opened form, in a closed fold Advanced above Start"
            (List.map
                (\( name, model ) ->
                    test name <|
                        \_ ->
                            form model
                                |> Expect.all
                                    [ Query.children [] >> Query.index 4 >> Query.has [ id "start-prompt" ]
                                    , Query.children []
                                        >> Query.index 5
                                        >> Query.find [ tag "button" ]
                                        >> Query.has [ id "start-advanced", containing [ exactText "Advanced" ], attribute (Html.Attributes.attribute "aria-expanded" "false") ]
                                    , Query.children [] >> Query.index 6 >> Query.has [ id "start-submit" ]
                                    , Query.hasNot [ text "Start without direnv" ]
                                    , Query.findAll [ tag "input", attribute (Html.Attributes.type_ "checkbox") ] >> Query.count (Expect.equal 0)
                                    ]
                )
                [ ( "on a plain start", filled ), ( "on a start on beads", selected ) ]
            )
        , test "shows unticked once Advanced is pressed" <|
            \_ ->
                apply [ toggleAdvanced ] filled
                    |> Expect.all
                        [ formTick False
                        , form
                            >> Query.find [ id "start-advanced" ]
                            >> Query.has [ attribute (Html.Attributes.attribute "aria-expanded" "true") ]
                        , form >> Query.has [ exactText "Start without direnv" ]
                        ]
        , test "is out of sight again once Advanced is pressed again" <|
            \_ ->
                apply [ toggleAdvanced, toggleAdvanced ] filled
                    |> form
                    |> Query.hasNot [ text "Start without direnv" ]
        , test "is out of sight again on the form closed and opened anew with the box unticked" <|
            \_ ->
                apply [ toggleAdvanced, Page.StartFormMsg StartForm.StartClosed, Page.StartFormMsg StartForm.StartOpened, listed ] filled
                    |> form
                    |> Query.hasNot [ text "Start without direnv" ]
        , describe "is out of sight, with the box unticked, on a form that was hidden with Advanced open and is shown again"
            (List.map
                (\( name, model, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs model
                                |> form
                                |> Query.hasNot [ text "Start without direnv" ]
                )
                [ ( "on beads after Close", selected, [ toggleAdvanced, Page.StartFormMsg StartForm.StartClosed, Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ] )
                , ( "on beads after docket took a ticked start", selected, [ toggleAdvanced, tickDirenv, Page.StartFormMsg StartForm.StartSubmitted, landed, tickAlpha "al-2", Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ] )
                , ( "by a refusal", filled, [ toggleAdvanced, Page.StartFormMsg StartForm.StartSubmitted, Page.StartFormMsg StartForm.StartClosed, refused ] )
                ]
            )
        , test "stays in sight on an open form when a second passes" <|
            \_ ->
                apply [ toggleAdvanced, Page.RetryTicked ] filled
                    |> formTick False
        , test "cannot be put out of sight while it is ticked" <|
            \_ ->
                apply [ toggleAdvanced, tickDirenv, toggleAdvanced ] filled
                    |> Expect.all
                        [ formTick True
                        , form >> Query.find [ id "start-advanced" ] >> Query.has [ disabled True ]
                        ]
        , test "stays in sight when it is unticked, on a form that was opened with it ticked" <|
            \_ ->
                apply [ tickDirenv, Page.StartFormMsg StartForm.StartClosed, Page.StartFormMsg StartForm.StartOpened, listed, Page.StartFormMsg (StartForm.StartWithoutDirenvPicked False) ] filled
                    |> formTick False
        , test "ticked, is shown ticked and sent as withoutDirenv" <|
            \_ ->
                apply [ tickDirenv ] filled
                    |> Expect.all
                        [ formTick True
                        , sentTick (Page.StartFormMsg StartForm.StartSubmitted) >> Expect.equal [ Ok True ]
                        ]
        , test "cannot be changed while the start waits" <|
            \_ ->
                apply [ tickDirenv, Page.StartFormMsg StartForm.StartSubmitted, Page.StartFormMsg (StartForm.StartWithoutDirenvPicked False) ] filled
                    |> Expect.all
                        [ formTick True
                        , form >> Query.find [ tag "input", attribute (Html.Attributes.type_ "checkbox") ] >> Query.has [ disabled True ]
                        ]
        , test "stays with the unsent form through Close and reopening" <|
            \_ ->
                apply [ tickDirenv, Page.StartFormMsg StartForm.StartClosed, Page.StartFormMsg StartForm.StartOpened, listed ] filled
                    |> formTick True
        , test "is cleared once docket has taken the start" <|
            \_ ->
                apply [ tickDirenv, Page.StartFormMsg StartForm.StartSubmitted, landed, Page.StartFormMsg StartForm.StartOpened, listed, toggleAdvanced ] filled
                    |> formTick False
        ]
