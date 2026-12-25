module StartTest exposing (suite)

{-| Starting a claude session from the page: the button and its form, the start
posted, its wait for docket apart from the threads' changes, and the session a
start is linked to.
-}

import Api
import Board
import Browser.Events
import Dict exposing (Dict)
import Expect exposing (Expectation)
import Fixtures
import Html.Attributes
import Http
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import RichText
import Sync
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, checked, class, containing, disabled, exactText, id, tag, text)


suite : Test
suite =
    describe "starting a session"
        [ theForm
        , posting
        , waiting
        , hiding
        , replies
        , reloading
        , waitingProject
        , severalStored
        , heldRefusals
        , restoredPages
        , linkedSessions
        ]


theForm : Test
theForm =
    describe "the button and the form"
        [ test "the page has the button and no form until it is pressed" <|
            \_ ->
                viewing start
                    |> Expect.all
                        [ Query.find [ id "start-button" ] >> Query.has [ exactText "Start a session" ]
                        , Query.hasNot [ id "start-box" ]
                        , buttonUnmarked
                        ]
        , test "pressing the button produces StartOpened" <|
            \_ ->
                viewing start
                    |> Query.find [ id "start-button" ]
                    |> Event.simulate Event.click
                    |> Event.expect Main.StartOpened
        , test "opening the form asks docket for the projects" <|
            \_ ->
                Main.requestsFor start Main.StartOpened
                    |> List.map (\r -> ( ( r.method, r.url ), ( r.headers, r.body ) ))
                    |> Expect.equal [ ( ( "GET", "/api/projects" ), ( [ ( "Docket-Page", "page-1" ) ], Nothing ) ) ]
        , test "the form offers the projects as listed, both modes with neither chosen, and an empty first prompt" <|
            \_ ->
                apply [ Main.StartOpened, listed ] start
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
                apply [ Main.StartOpened, unreachable ] start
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
                            form filled
                                |> Query.find control
                                |> Event.simulate event
                                |> Event.expect msg
                )
                [ ( "a project", [ valued "shop" ], ( Event.click, Main.StartProjectPicked "shop" ) )
                , ( "a mode", [ valued "bypassPermissions" ], ( Event.click, Main.StartModePicked "bypassPermissions" ) )
                , ( "the first prompt", [ id "start-prompt" ], ( Event.input "fix it", Main.StartPromptTyped "fix it" ) )
                , ( "Start", [ id "start-submit" ], ( Event.click, Main.StartSubmitted ) )
                , ( "close", [ id "start-close" ], ( Event.click, Main.StartClosed ) )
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
                                    , apply [ Main.StartOpened ] >> form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                    ]
                )
                [ ( "with Esc", Main.EscapePressed ), ( "with its close button", Main.StartClosed ) ]
            )
        , test "with the Report window open too, Esc hides the form and keeps its text, and only the next Esc closes the window" <|
            \_ ->
                apply [ Main.ReportOpened, Main.ReportTyped "too small" ] filled
                    |> Expect.all
                        [ apply [ Main.EscapePressed ]
                            >> Expect.all
                                [ viewing >> Query.hasNot [ id "start-box" ]
                                , viewing >> Query.find [ id "report-text" ] >> Query.has [ valued "too small" ]
                                , apply [ Main.StartOpened ] >> form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                ]
                        , apply [ Main.EscapePressed, Main.EscapePressed ] >> viewing >> Query.hasNot [ id "report-box" ]
                        ]
        , test "with a file open under the form, Esc hides the form and leaves the file panel, and only the next Esc closes it" <|
            \_ ->
                apply [ Main.FileOpened "s1" "web/cart.go" Nothing ] filled
                    |> Expect.all
                        [ viewing >> Query.has [ id "start-box" ]
                        , apply [ Main.EscapePressed ]
                            >> Expect.all
                                [ viewing >> Query.hasNot [ id "start-box" ]
                                , viewing >> Query.findAll [ dataPiece "file-panel" ] >> Query.count (Expect.equal 1)
                                ]
                        , apply [ Main.EscapePressed, Main.EscapePressed ] >> viewing >> Query.findAll [ dataPiece "file-panel" ] >> Query.count (Expect.equal 0)
                        ]
        , describe "the form coming or going ahead of the lanes leaves the page's other parts in their places, with c1 focused"
            (List.map
                (\( name, msgs, last ) ->
                    test name <|
                        \_ ->
                            apply (Main.CardFocused "c1" :: msgs) start
                                |> viewing
                                |> Expect.all
                                    [ Query.has [ id "card-c1" ]
                                    , Query.children []
                                        >> Query.index 0
                                        >> Fixtures.childrenAre [ Fixtures.Empty, Fixtures.Empty, Fixtures.Empty, Fixtures.Empty, Fixtures.Empty, last ]
                                    , Query.find [ id "bar" ]
                                        >> Fixtures.childrenAre
                                            [ Fixtures.Holds (tag "h1")
                                            , Fixtures.Holds (dataPiece "tabs")
                                            , Fixtures.Holds (dataPart "keys-hint")
                                            , Fixtures.Holds (id "start-button")
                                            , Fixtures.Holds (id "report-button")
                                            ]
                                    ]
                )
                [ ( "an opened form is the last part of the reporter area, under the bar with its buttons", [ Main.StartOpened, listed ], Fixtures.Holds (id "start-box") )
                , ( "a closed form leaves an empty node", [ Main.StartOpened, listed, Main.StartClosed ], Fixtures.Empty )
                ]
            )
        , test "with the key list open over the form, Esc closes the list and leaves the form with its text, and only the next Esc hides the form" <|
            \_ ->
                apply [ Main.KeyListToggled ] filled
                    |> Expect.all
                        [ apply [ Main.EscapePressed ]
                            >> Expect.all
                                [ viewing >> Query.hasNot [ dataPiece "key-list" ]
                                , form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                ]
                        , apply [ Main.EscapePressed, Main.EscapePressed ] >> viewing >> Query.hasNot [ id "start-box" ]
                        ]
        , describe "with a bead open over the form, closing the bead leaves the form with its text"
            (List.map
                (\( name, close ) ->
                    test name <|
                        \_ ->
                            apply [ Main.BeadOpened "sh-12" "/work/shop", close ] filled
                                |> Expect.all
                                    [ viewing >> Query.hasNot [ dataPiece "bead-panel" ]
                                    , form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                    ]
                )
                [ ( "with Esc", Main.EscapePressed )

                -- The shell reports a click outside the bead panel, the form
                -- included, as BeadClosed.
                , ( "with a click in the form", Main.BeadClosed )
                ]
            )
        , test "the open form keeps what was chosen and typed through a switch to the Backlog tab and back" <|
            \_ ->
                let
                    holdsIt : Main.Model -> Expectation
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
                        [ apply [ Main.TabOpened "backlog" ] >> holdsIt
                        , apply [ Main.TabOpened "backlog", Main.TabOpened "board" ] >> holdsIt
                        ]
        , describe "a card key typed in the form does nothing"
            (List.map
                (\( name, key, tagName ) ->
                    test name <|
                        \_ ->
                            apply [ Main.CardFocused "c1", Main.StartOpened, listed ] start
                                |> (\m -> Decode.decodeValue (Main.cardKeyDecoder m) (keyIn key tagName))
                                |> Result.toMaybe
                                |> Expect.equal Nothing
                )
                [ ( "a letter in the first prompt", "a", "TEXTAREA" ), ( "u on a choice", "u", "INPUT" ) ]
            )
        ]


posting : Test
posting =
    describe "submitting"
        [ test "posts the project, mode and first prompt with the page and change ids" <|
            \_ ->
                starts filled Main.StartSubmitted
                    |> Expect.equal [ startPost "page-1" "page-1:s1" prompt ]
        , test "posts a blank first prompt as it is, for docket to say what is missing" <|
            \_ ->
                starts (apply [ Main.StartPromptTyped "  " ] filled) Main.StartSubmitted
                    |> Expect.equal [ startPost "page-1" "page-1:s1" "  " ]
        , test "stores the start, apart from the changes, under its change id" <|
            \_ ->
                writesOf Main.StartSubmitted filled
                    |> Expect.equal [ "add page-1:s1" ]
        , test "leaves the form open, frozen with its text and marked not sent yet" <|
            \_ ->
                apply [ Main.StartSubmitted ] filled
                    |> Expect.all [ frozen, viewing >> buttonUnmarked ]
        , test "posts the start at once while a pick is still out" <|
            \_ ->
                starts (apply [ pick ] filled) Main.StartSubmitted
                    |> Expect.equal [ startPost "page-1" "page-1:s1" prompt ]
        , test "a second start after a confirmed one has its own change id" <|
            \_ ->
                starts (apply [ Main.StartSubmitted, landed, Main.StartOpened, listed, Main.StartProjectPicked "docket", Main.StartModePicked "auto", Main.StartPromptTyped prompt ] filled) Main.StartSubmitted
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
                                    [ \m -> Main.requestsFor m Main.StartSubmitted |> Expect.equal []
                                    , writesOf Main.StartSubmitted >> Expect.equal []
                                    ]
                )
                [ ( "while the start is out", [ Main.StartSubmitted ] )
                , ( "while it waits to be sent again", [ Main.StartSubmitted, failed ] )
                ]
            )
        , test "a failed attempt is not sent again at once and leaves the start stored and the form frozen" <|
            \_ ->
                apply [ Main.StartSubmitted ] filled
                    |> Expect.all
                        [ \m -> Main.requestsFor m failed |> Expect.equal []
                        , writesOf failed >> Expect.equal []
                        , apply [ failed ] >> frozen
                        ]
        , test "is sent again with the same change id after 1, 2, 4, 8, 10 and 10 s" <|
            \_ ->
                retriesAlong 6 (apply [ Main.StartSubmitted ] filled)
                    |> Expect.equal
                        (List.map (\wait -> ( wait, [ startPost "page-1" "page-1:s1" prompt ] )) [ 1, 2, 4, 8, 10, 10 ])
        , describe "a pick on a thread is sent at once and lands"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs filled
                                |> Expect.all
                                    [ \m -> Main.requestsFor m pick |> Expect.equal [ Api.answerRequest "page-1" "page-1:1" "c1" "8080" ]
                                    , apply [ pick ] >> writesOf pickLanded >> Expect.equal [ "remove page-1:1" ]
                                    , apply [ pick, pickLanded ] >> viewing >> cardUnmarked "c1"
                                    , apply [ pick, pickLanded ] >> frozen
                                    ]
                )
                [ ( "while the start is out", [ Main.StartSubmitted ] )
                , ( "while the start waits to be sent again", [ Main.StartSubmitted, failed ] )
                ]
            )
        , test "stays on its frozen form through a switch to the Backlog tab and back, and is still sent" <|
            \_ ->
                apply [ Main.StartSubmitted, Main.TabOpened "backlog" ] filled
                    |> Expect.all
                        [ frozen
                        , apply [ Main.TabOpened "board" ] >> frozen
                        , apply [ failed ] >> ticksToStart >> Expect.equal ( 1, [ startPost "page-1" "page-1:s1" prompt ] )
                        ]
        , test "u does not take it back" <|
            \_ ->
                apply [ Main.StartSubmitted ] filled
                    |> Expect.all
                        [ \m -> Main.requestsFor m Main.UndoKeyed |> Expect.equal []
                        , writesOf Main.UndoKeyed >> Expect.equal []
                        , apply [ Main.UndoKeyed ] >> frozen
                        , apply [ Main.UndoKeyed, failed ] >> ticksToStart >> Expect.equal ( 1, [ startPost "page-1" "page-1:s1" prompt ] )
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
                            apply [ Main.StartSubmitted ] filled
                                |> Expect.all
                                    [ apply [ close ] >> viewing >> Query.hasNot [ id "start-box" ]
                                    , apply [ close ] >> viewing >> buttonMarked
                                    , writesOf close >> Expect.equal []
                                    , apply [ close, failed ] >> ticksToStart >> Expect.equal ( 1, [ startPost "page-1" "page-1:s1" prompt ] )
                                    ]
                )
                [ ( "with Esc", Main.EscapePressed ), ( "with its close button", Main.StartClosed ) ]
            )
        , test "the button shows it again, still frozen, and drops its own mark" <|
            \_ ->
                apply [ Main.StartSubmitted, Main.EscapePressed, Main.StartOpened, listed ] filled
                    |> Expect.all [ frozen, viewing >> buttonUnmarked ]
        , describe "coming back to the page asks for the board alone and leaves the form shown or hidden"
            (List.map
                (\( name, msgs, forms ) ->
                    test name <|
                        \_ ->
                            apply msgs filled
                                |> Expect.all
                                    [ \m -> Main.requestsFor m comeBack |> Expect.equal [ Api.boardRequest "page-1" Fixtures.board.seq Nothing ]
                                    , apply [ comeBack ] >> viewing >> Query.findAll [ id "start-box" ] >> Query.count (Expect.equal forms)
                                    ]
                )
                [ ( "with the start out and the form shown", [ Main.StartSubmitted ], 1 )
                , ( "with the start out and the form hidden", [ Main.StartSubmitted, Main.EscapePressed ], 0 )
                , ( "with the start waiting to be sent again and the form shown", [ Main.StartSubmitted, failed ], 1 )
                , ( "with the start waiting to be sent again and the form hidden", [ Main.StartSubmitted, failed, Main.EscapePressed ], 0 )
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
                [ ( "with the form shown", [ Main.StartSubmitted ] )
                , ( "with the form hidden", [ Main.StartSubmitted, Main.EscapePressed ] )
                ]
            )
        , test "the form opened after a confirmed start is empty and editable" <|
            \_ ->
                apply [ Main.StartSubmitted, landed, Main.StartOpened, listed ] filled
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
                [ ( "with the form shown", [ Main.StartSubmitted ] )
                , ( "opening a hidden form", [ Main.StartSubmitted, Main.EscapePressed ] )
                ]
            )
        , test "a refused start edited and submitted again posts the new text and drops the refusal" <|
            \_ ->
                apply [ Main.StartSubmitted, refused, Main.StartPromptTyped "try again" ] filled
                    |> Expect.all
                        [ \m -> starts m Main.StartSubmitted |> List.map .body |> Expect.equal [ Just (body "try again") ]
                        , apply [ Main.StartSubmitted ] >> form >> Expect.all [ Query.has [ id "start-box" ], Query.hasNot [ dataPart "refused" ] ]
                        ]
        ]


reloading : Test
reloading =
    describe "a reload with a start not confirmed"
        [ test "posts it again under its change id, from the new page" <|
            \_ ->
                starts reloaded Main.Started
                    |> Expect.equal [ startPost "page-2" "page-1:s1" prompt ]
        , test "hides the form and marks the button" <|
            \_ ->
                viewing reloaded
                    |> Expect.all [ Query.hasNot [ id "start-box" ], buttonMarked ]
        , test "the button shows the form frozen with the stored start, and a submit posts nothing" <|
            \_ ->
                apply [ Main.StartOpened, listed ] reloaded
                    |> Expect.all
                        [ frozen
                        , \m -> Main.requestsFor m Main.StartSubmitted |> Expect.equal []
                        ]
        , test "a refusal opens the form with the stored text, editable" <|
            \_ ->
                apply [ refused ] reloaded
                    |> Expect.all
                        [ form >> Query.find [ dataPart "refused" ] >> Query.has [ text refusal ]
                        , form >> Query.find [ id "start-prompt" ] >> Expect.all [ Query.has [ valued prompt ], Query.hasNot [ disabled True ] ]
                        ]
        , test "a refusal that opens the form asks for the projects to choose from again" <|
            \_ ->
                Main.requestsFor reloaded refused
                    |> List.map .url
                    |> List.member "/api/projects"
                    |> Expect.equal True
        , test "a press of the newer-page bar's Reload button leaves the waiting start in storage, to be posted again" <|
            \_ ->
                let
                    postedFromStorageAfter : List Main.Msg -> List Post
                    postedFromStorageAfter msgs =
                        starts (reload "page-2" (storageAfter msgs filled [])) Main.Started
                in
                ( postedFromStorageAfter [ Main.StartSubmitted ]
                , postedFromStorageAfter [ Main.StartSubmitted, Main.ReloadPressed ]
                )
                    |> Expect.equal
                        ( [ startPost "page-2" "page-1:s1" prompt ]
                        , [ startPost "page-2" "page-1:s1" prompt ]
                        )
        , test "a press of the bottom line's Reload button posts nothing itself, and the page loaded anew posts the waiting start once" <|
            \_ ->
                let
                    lineShown : List Main.Msg
                    lineShown =
                        [ Main.StartSubmitted, boardCheckFailed, boardCheckFailed ]
                in
                apply lineShown filled
                    |> Expect.all
                        [ viewing
                            >> Query.find [ dataPiece "sync" ]
                            >> Query.find [ tag "button" ]
                            >> Event.simulate Event.click
                            >> Event.expect Main.ReloadPressed
                        , \m -> starts m Main.ReloadPressed |> Expect.equal []
                        , \_ ->
                            starts (reload "page-2" (storageAfter (lineShown ++ [ Main.ReloadPressed ]) filled [])) Main.Started
                                |> Expect.equal [ startPost "page-2" "page-1:s1" prompt ]
                        ]
        , test "a confirmation takes it out of storage and unmarks the button" <|
            \_ ->
                reloaded
                    |> Expect.all
                        [ writesOf landed >> Expect.equal [ "remove page-1:s1" ]
                        , apply [ landed ] >> viewing >> buttonUnmarked
                        ]
        ]


waitingProject : Test
waitingProject =
    describe "the project of a waiting start"
        [ describe "is shown, chosen and frozen, whatever the project list says"
            (List.map
                (\( name, model ) ->
                    test name <|
                        \_ ->
                            showsWaitingProject model
                )
                [ ( "after a reload, before the list arrives", apply [ Main.StartOpened ] reloaded )
                , ( "after a reload, when the list cannot be fetched", apply [ Main.StartOpened, unreachable ] reloaded )
                , ( "after a reload, when the list is empty", apply [ Main.StartOpened, Main.ProjectsLoaded (Ok []) ] reloaded )
                , ( "after a reload, when the list lacks it", apply [ Main.StartOpened, Main.ProjectsLoaded (Ok [ "shop" ]) ] reloaded )
                , ( "when a later list lacks it", apply [ Main.StartSubmitted, Main.EscapePressed, Main.StartOpened, Main.ProjectsLoaded (Ok [ "shop" ]) ] filled )
                ]
            )
        , describe "a list already held is kept when fetching it again fails"
            (List.map
                (\( name, msgs, stillHeld ) ->
                    test name <|
                        \_ ->
                            apply (msgs ++ [ Main.StartClosed, Main.StartOpened, unreachable ]) filled
                                |> stillHeld
                )
                [ ( "on a form not yet submitted", [], offersBothProjects )
                , ( "on a waiting form", [ Main.StartSubmitted ], frozen )
                ]
            )
        ]


severalStored : Test
severalStored =
    describe "two starts in storage, left by two tabs"
        [ describe "sends the first alone, and the second once the first is answered"
            (List.map
                (\( name, answer, write ) ->
                    test name <|
                        \_ ->
                            twoReloaded
                                |> Expect.all
                                    [ \m -> starts m Main.Started |> Expect.equal [ startPost "page-2" "page-1:s1" prompt ]
                                    , writesOf answer >> Expect.equal [ write ]
                                    , \m -> starts m answer |> Expect.equal [ secondPost ]
                                    ]
                )
                [ ( "with a confirmation, which removes the first", landed, "remove page-1:s1" )
                , ( "with a refusal, which keeps the first in storage", refused, "replace page-1:s1" )
                ]
            )
        , test "keeps the button marked and shows the second frozen once the first is confirmed" <|
            \_ ->
                apply [ landed ] twoReloaded
                    |> Expect.all
                        [ apply [ Main.StartClosed ] >> viewing >> buttonMarked
                        , apply [ Main.StartOpened, listed ] >> frozenHolding "shop" "bypassPermissions" secondPrompt
                        ]
        , test "closes the form and unmarks the button once both are confirmed" <|
            \_ ->
                apply [ landed ] twoReloaded
                    |> Expect.all
                        [ writesOf secondLanded >> Expect.equal [ "remove page-3:s1" ]
                        , apply [ secondLanded ] >> viewing >> Query.hasNot [ id "start-box" ]
                        , apply [ secondLanded ] >> viewing >> buttonUnmarked
                        ]
        , test "a refusal of the first opens the form on the second, frozen, with no refusal shown, and asks for the projects" <|
            \_ ->
                twoReloaded
                    |> Expect.all
                        [ apply [ refused, listed ] >> frozenHolding "shop" "bypassPermissions" secondPrompt
                        , apply [ refused, listed ] >> form >> Query.hasNot [ dataPart "refused" ]
                        , \m -> Main.requestsFor m refused |> List.map .url |> List.member "/api/projects" |> Expect.equal True
                        ]
        , test "gives a refused first start its text back, editable, once the second is confirmed" <|
            \_ ->
                apply [ refused, listed ] twoReloaded
                    |> Expect.all
                        [ writesOf secondLanded >> List.sort >> Expect.equal [ "remove page-1:s1", "remove page-3:s1" ]
                        , apply [ secondLanded ] >> editableWith refusal
                        , apply [ secondLanded ] >> viewing >> buttonUnmarked
                        ]
        ]


heldRefusals : Test
heldRefusals =
    describe "refused starts held for the owner"
        [ test "a second refusal gives back the first, with its own reason, and keeps the second in storage" <|
            \_ ->
                apply [ refused, listed ] twoReloaded
                    |> Expect.all
                        [ writesOf secondRefused >> List.sort >> Expect.equal [ "remove page-1:s1", "replace page-3:s1" ]
                        , apply [ secondRefused ] >> editableWith refusal
                        ]
        , describe "typing in the first prompt keeps that start on the form, its project, mode and reason, and the second in storage"
            (List.map
                (\( name, typed, left ) ->
                    test name <|
                        \_ ->
                            bothRefused
                                |> Expect.all
                                    [ apply (List.map Main.StartPromptTyped typed) >> editableHolding "docket" "auto" left refusal
                                    , \m ->
                                        storageAfter (List.map Main.StartPromptTyped typed) m heldStorage
                                            |> List.map (Encode.encode 0)
                                            |> Expect.equal (List.map (Encode.encode 0) heldStorage)
                                    ]
                )
                [ ( "changed to other text", [ "try again" ], "try again" )
                , ( "emptied", [ "" ], "" )
                , ( "emptied and typed anew", [ "", "n", "new prompt" ], "new prompt" )
                ]
            )
        , describe "closing with Esc or the close button while the first prompt is empty or blank, and opening again, brings the second, which leaves storage at the opening"
            (List.map
                (\( name, left, close ) ->
                    test name <|
                        \_ ->
                            apply [ Main.StartPromptTyped left ] bothRefused
                                |> Expect.all
                                    [ writesOf close >> Expect.equal []
                                    , apply [ close ] >> writesOf Main.StartOpened >> Expect.equal [ "remove page-3:s1" ]
                                    , apply [ close, Main.StartOpened, listed ] >> secondGivenBack
                                    ]
                )
                [ ( "with Esc on an empty prompt", "", Main.EscapePressed )
                , ( "with Esc on a blank prompt", "  ", Main.EscapePressed )
                , ( "with its close button on an empty prompt", "", Main.StartClosed )
                , ( "with its close button on a blank prompt", "  ", Main.StartClosed )
                ]
            )
        , test "submitting the first shows it alone while it is sent, and its confirmation brings the second" <|
            \_ ->
                bothRefused
                    |> Expect.all
                        [ writesOf Main.StartSubmitted >> Expect.equal [ "add page-2:s1" ]
                        , apply [ Main.StartSubmitted ] >> frozen
                        , apply [ Main.StartSubmitted ] >> writesOf resubmitLanded >> List.sort >> Expect.equal [ "remove page-2:s1", "remove page-3:s1" ]
                        , apply [ Main.StartSubmitted, resubmitLanded ] >> secondGivenBack
                        ]
        , test "a refusal of the submitted one brings the older second first, then the submitted one with its new reason" <|
            \_ ->
                apply [ Main.StartSubmitted ] bothRefused
                    |> Expect.all
                        [ writesOf resubmitRefused >> List.sort >> Expect.equal [ "remove page-3:s1", "replace page-2:s1" ]
                        , apply [ resubmitRefused ] >> secondGivenBack
                        , apply (resubmitRefused :: movedOn) >> editableWith laterRefusal
                        ]
        , describe "closing and reopening the form otherwise keeps the start given back"
            (List.map
                (\( name, close ) ->
                    test name <|
                        \_ ->
                            apply [ close ] bothRefused
                                |> Expect.all
                                    [ writesOf Main.StartOpened >> Expect.equal []
                                    , apply [ Main.StartOpened, listed ] >> editableHolding "docket" "auto" prompt refusal
                                    ]
                )
                [ ( "with Esc on a prompt with text", Main.EscapePressed )
                , ( "with its close button on a prompt with text", Main.StartClosed )
                ]
            )
        , test "three refused starts are given back one at a time, oldest first" <|
            \_ ->
                apply [ refused, listed, secondRefused, thirdRefused ] (reload "page-2" threeStored)
                    |> Expect.all
                        [ editableWith refusal
                        , apply movedOn >> secondGivenBack
                        , apply (movedOn ++ movedOn) >> editableHolding "shop" "auto" thirdPrompt laterRefusal
                        ]
        , test "a reload with a start still waiting sends that one alone, and its answer gives the held one back" <|
            \_ ->
                storageAfter [ refused ] twoReloaded twoStored
                    |> reload "page-4"
                    |> Expect.all
                        [ viewing >> Query.hasNot [ id "start-box" ]
                        , viewing >> buttonMarked
                        , \m ->
                            starts m Main.Started
                                |> Expect.equal [ { secondPost | headers = [ ( "Docket-Change", "page-3:s1" ), ( "Docket-Page", "page-4" ) ] } ]
                        , apply [ Main.StartOpened, listed ] >> frozenHolding "shop" "bypassPermissions" secondPrompt
                        , apply [ Main.StartOpened, listed ] >> form >> Query.hasNot [ dataPart "refused" ]
                        , apply [ secondLanded, listed ] >> editableWith refusal
                        ]
        , test "a reload with none waiting shows the form at once on the oldest held start, editable, sends nothing and keeps the later one held" <|
            \_ ->
                reload "page-4" twoHeld
                    |> Expect.all
                        [ form >> Query.find [ id "start-prompt" ] >> Query.has [ valued secondPrompt ]
                        , apply [ listed ] >> secondGivenBack
                        , \m -> starts m Main.Started |> Expect.equal []
                        , ticksToStart >> Tuple.second >> Expect.equal []
                        , viewing >> buttonUnmarked
                        , apply (listed :: movedOn) >> editableHolding "shop" "auto" thirdPrompt laterRefusal
                        ]
        , describe "the writes to storage made at load remove only a held start the form shows"
            (List.map
                (\( name, flags, written ) ->
                    test name <|
                        \_ ->
                            Main.unsentWritesAtStart flags
                                |> List.map named
                                |> Expect.equal written
                )
                [ ( "held starts and none waiting: the oldest, which is shown", flagsHolding "page-4" twoHeld, [ "remove page-3:s1" ] )
                , ( "a report's page: none", { page = "page-4", pageBuild = "build-1", report = Just "r1", view = "board", unsent = Just (asStored twoHeld), touch = False }, [] )
                , ( "the style guide: none", { page = "page-4", pageBuild = "build-1", report = Nothing, view = "style-guide", unsent = Just (asStored twoHeld), touch = False }, [] )
                , ( "a start waiting before a held one: none", flagsHolding "page-4" (storageAfter [ refused ] twoReloaded twoStored), [] )
                , ( "no held start: none", flagsHolding "page-4" [], [] )
                ]
            )
        , test "a second reload does not bring back the start shown at the first, and shows the next held one" <|
            \_ ->
                reload "page-5" (storageAtLoad "page-4" twoHeld)
                    |> apply [ listed ]
                    |> editableHolding "shop" "auto" thirdPrompt laterRefusal
        , describe "a page loaded asks for the projects only for a form it shows"
            (List.map
                (\( name, model, asks ) ->
                    test name <|
                        \_ ->
                            Main.requestsFor model Main.Started
                                |> List.map .url
                                |> List.member "/api/projects"
                                |> Expect.equal asks
                )
                [ ( "shown on a held start", heldOnly, True )
                , ( "hidden with its start waiting", reloaded, False )
                ]
            )
        , test "a confirmation that gives a held start back asks for the projects the form lacks" <|
            \_ ->
                Main.requestsFor (apply [ refused, unreachable ] twoReloaded) secondLanded
                    |> List.map .url
                    |> List.member "/api/projects"
                    |> Expect.equal True
        ]


restoredPages : Test
restoredPages =
    describe "a page restored from a report"
        [ test "draws the waiting form and never sends its start" <|
            \_ ->
                restoredFrom (apply [ Main.StartSubmitted ] filled)
                    |> Expect.all
                        [ frozen
                        , ticksToStart >> Tuple.second >> Expect.equal []
                        ]
        , test "draws a refused form with its refusal" <|
            \_ ->
                restoredFrom (apply [ Main.StartSubmitted, refused ] filled)
                    |> editableWith refusal
        , test "leaves a start in storage alone" <|
            \_ ->
                Main.init { page = "page-2", pageBuild = "build-1", report = Just "r1", view = "board", unsent = storedStart, touch = False }
                    |> Tuple.first
                    |> (\m -> starts m Main.Started)
                    |> Expect.equal []
        , describe "loading a report with no start writes nothing to storage for a start"
            (List.map
                (\( name, model ) ->
                    test name <|
                        \_ ->
                            writesOf (Main.ReportLoaded (reportOf start)) model
                                |> Expect.equal []
                )
                [ ( "with a start waiting", reloaded )
                , ( "with a refused start held", bothRefused )
                ]
            )
        , describe "brings the next held start to a form emptied, closed and opened, without writing storage"
            (List.map
                (\( name, close ) ->
                    test name <|
                        \_ ->
                            restoredFrom bothRefused
                                |> apply [ emptied, close ]
                                |> Expect.all
                                    [ writesOf Main.StartOpened >> Expect.equal []
                                    , apply [ Main.StartOpened, listed ] >> secondGivenBack
                                    ]
                )
                [ ( "closed with Esc", Main.EscapePressed )
                , ( "closed with its close button", Main.StartClosed )
                ]
            )
        ]


linkedSessions : Test
linkedSessions =
    describe "a session docket started"
        [ test "has a stack in its project's lane before it posts an ask, headed started by docket over its first prompt" <|
            \_ ->
                loaded [ linked [] ]
                    |> viewing
                    |> Query.find [ dataPiece "board" ]
                    |> Expect.all
                        [ Query.find [ dataPart "project" ] >> Query.has [ exactText "/work/docket" ]
                        , Query.find [ dataPiece "stack" ] >> Query.has [ exactText "started by docket" ]
                        , Query.find [ dataPiece "stack" ] >> Query.has [ exactText prompt ]
                        ]
        , test "keeps its heading over its cards once it asks" <|
            \_ ->
                loaded [ linked [ Fixtures.card ] ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.has [ exactText "started by docket" ]
                        , Query.has [ exactText prompt ]
                        , Query.has [ id "card-c1" ]
                        ]
        , test "shows up when a changes reply brings it with no card" <|
            \_ ->
                apply [ Main.BoardChanged Nothing (boardOf 2 [ linked [] ]) ] start
                    |> viewing
                    |> Query.findAll [ dataPiece "stack" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 1 >> Query.has [ exactText prompt ]
                        ]
        , test "no other session says it was started by docket" <|
            \_ ->
                viewing start
                    |> Query.hasNot [ text "started by docket" ]
        , describe "that is landing says so beside started by docket"
            (List.map
                (\( name, cards ) ->
                    test name <|
                        \_ ->
                            loaded [ landing cards ]
                                |> viewing
                                |> Query.find [ dataPiece "stack" ]
                                |> Query.find [ dataPart "started" ]
                                |> Expect.all
                                    [ Query.find [ dataPart "started-label" ] >> Query.has [ exactText "started by docket" ]
                                    , Query.find [ dataPart "landing" ] >> Query.has [ exactText "landing" ]
                                    ]
                )
                [ ( "over its cards", [ Fixtures.card ] )
                , ( "with no card left to show", [] )
                ]
            )
        , test "with a land note shows it word for word where it says landing" <|
            \_ ->
                loaded [ noted "restart failed: rex could not open the tab: no window" ]
                    |> viewing
                    |> Query.find [ dataPiece "stack" ]
                    |> Query.find [ dataPart "started" ]
                    |> Query.find [ dataPart "landing" ]
                    |> Query.has [ exactText "restart failed: rex could not open the tab: no window" ]
        , test "that is not landing does not say it is" <|
            \_ ->
                loaded [ linked [] ]
                    |> viewing
                    |> Query.findAll [ dataPart "landing" ]
                    |> Query.count (Expect.equal 0)
        , test "with no card is left out of the masthead's counts" <|
            \_ ->
                loaded [ Fixtures.session [ Fixtures.card ], linked [] ]
                    |> viewing
                    |> Query.find [ dataPiece "masthead" ]
                    |> Query.find [ dataPart "summary" ]
                    |> Query.has [ exactText "1 stack: 1 open, 0 answered, 0 parked" ]
        , describe "that is waiting keeps its stack, flagged only while a card is shown"
            (List.map
                (\( name, cards, ( flags, headings ) ) ->
                    test name <|
                        \_ ->
                            let
                                base : Board.Session
                                base =
                                    linked cards
                            in
                            loaded [ { base | waiting = Just { waitingFor = "permission prompt", message = "I'll run the migration now.", messageDoc = RichText.fromText "I'll run the migration now." } } ]
                                |> viewing
                                |> Query.find [ dataPiece "stack" ]
                                |> Expect.all
                                    [ Query.has [ exactText "started by docket" ]
                                    , Query.findAll [ dataPart "waiting" ] >> Query.count (Expect.equal flags)
                                    , \stack ->
                                        Expect.all
                                            (List.map (\( place, part ) -> Query.children [] >> Query.index place >> Query.has [ dataPart part ]) headings)
                                            stack
                                    ]
                )
                [ ( "with no card it is not flagged", [], ( 0, [ ( 1, "started" ) ] ) )
                , ( "with an open card it is flagged", [ Fixtures.card ], ( 1, [ ( 1, "started" ), ( 2, "waiting" ) ] ) )
                , ( "with only a sent card it is not flagged", [ sentCard ], ( 0, [ ( 1, "started" ) ] ) )
                ]
            )
        ]



-- PAGES AND MESSAGES


{-| A page showing one stack with one open card.
-}
start : Main.Model
start =
    apply [ Main.BoardLoaded Nothing (Ok Fixtures.board) ] Fixtures.fresh


{-| The form open and filled in.
-}
filled : Main.Model
filled =
    apply
        [ Main.StartOpened
        , listed
        , Main.StartProjectPicked "docket"
        , Main.StartModePicked "auto"
        , Main.StartPromptTyped prompt
        ]
        start


{-| What storage holds after the filled form was submitted.
-}
storedStart : Maybe String
storedStart =
    Main.unsentWritesFor filled Main.StartSubmitted
        |> List.foldl Fixtures.storageWrite []
        |> Encode.list identity
        |> Encode.encode 0
        |> Just


{-| The page reloaded while its start was not confirmed.
-}
reloaded : Main.Model
reloaded =
    Main.init { page = "page-2", pageBuild = "build-1", report = Nothing, view = "board", unsent = storedStart, touch = False }
        |> Tuple.first


{-| The page reloaded with the filled start in storage and, after it, one that
another tab submitted.
-}
twoReloaded : Main.Model
twoReloaded =
    reload "page-2" twoStored


twoStored : List Encode.Value
twoStored =
    (Main.unsentWritesFor filled Main.StartSubmitted
        ++ submittedInTab "page-3" "shop" "bypassPermissions" secondPrompt
    )
        |> List.foldl Fixtures.storageWrite []


{-| The two stored starts and, after them, one of a third tab.
-}
threeStored : List Encode.Value
threeStored =
    submittedInTab "page-6" "shop" "auto" thirdPrompt
        |> List.foldl Fixtures.storageWrite twoStored


{-| The writes of another tab that submits this start.
-}
submittedInTab : String -> String -> String -> String -> List Encode.Value
submittedInTab page project mode firstPrompt =
    let
        tab : Main.Model
        tab =
            Main.init { page = page, pageBuild = "build-1", report = Nothing, view = "board", unsent = Nothing, touch = False }
                |> Tuple.first
                |> apply
                    [ Main.StartOpened
                    , listed
                    , Main.StartProjectPicked project
                    , Main.StartModePicked mode
                    , Main.StartPromptTyped firstPrompt
                    ]
    in
    Main.unsentWritesFor tab Main.StartSubmitted


{-| The page loaded with this in storage.
-}
reload : String -> List Encode.Value -> Main.Model
reload page held =
    Main.init (flagsHolding page held)
        |> Tuple.first


{-| What the board's page is started with when storage holds this.
-}
flagsHolding : String -> List Encode.Value -> Main.Flags
flagsHolding page held =
    { page = page, pageBuild = "build-1", report = Nothing, view = "board", unsent = Just (asStored held), touch = False }


asStored : List Encode.Value -> String
asStored held =
    Encode.encode 0 (Encode.list identity held)


{-| What storage holds once the page has loaded with this in it.
-}
storageAtLoad : String -> List Encode.Value -> List Encode.Value
storageAtLoad page held =
    List.foldl Fixtures.storageWrite held (Main.unsentWritesAtStart (flagsHolding page held))


{-| Storage with two refused starts held and none waiting: the second tab's and,
after it, the third's.
-}
twoHeld : List Encode.Value
twoHeld =
    storageAfter [ refused, secondRefused, thirdRefused ] (reload "page-2" threeStored) threeStored


{-| What storage holds after the page takes these messages.
-}
storageAfter : List Main.Msg -> Main.Model -> List Encode.Value -> List Encode.Value
storageAfter msgs model stored =
    msgs
        |> List.foldl
            (\msg ( m, held ) ->
                ( apply [ msg ] m, List.foldl Fixtures.storageWrite held (Main.unsentWritesFor m msg) )
            )
            ( model, stored )
        |> Tuple.second


{-| Both stored starts refused: the first given back, the second held.
-}
bothRefused : Main.Model
bothRefused =
    apply [ refused, listed, secondRefused ] twoReloaded


{-| What storage holds once both are refused.
-}
heldStorage : List Encode.Value
heldStorage =
    storageAfter [ refused, secondRefused ] twoReloaded twoStored


{-| The page reloaded with a refused start held and none waiting.
-}
heldOnly : Main.Model
heldOnly =
    reload "page-4" heldStorage


restoredFrom : Main.Model -> Main.Model
restoredFrom live =
    Main.init { page = "page-2", pageBuild = "build-1", report = Just "r1", view = "board", unsent = Nothing, touch = False }
        |> Tuple.first
        |> apply [ Main.ReportLoaded (reportOf live) ]


{-| The report filed from this page, as read back.
-}
reportOf : Main.Model -> Result String Main.Report
reportOf model =
    Fixtures.filedPage { x = 0, y = 0 } model
        |> Decode.decodeValue Main.reportDecoder
        |> Result.mapError Decode.errorToString


apply : List Main.Msg -> Main.Model -> Main.Model
apply msgs model =
    List.foldl (\msg m -> Main.update msg m |> Tuple.first) model msgs


prompt : String
prompt =
    "/workflow:majordomo fix the flaky test"


secondPrompt : String
secondPrompt =
    "add the basket"


thirdPrompt : String
thirdPrompt =
    "tidy the readme"


secondPost : Post
secondPost =
    { method = "POST"
    , url = "/api/sessions/start"
    , headers = [ ( "Docket-Change", "page-3:s1" ), ( "Docket-Page", "page-2" ) ]
    , body = Just (Ok (Dict.fromList [ ( "project", "shop" ), ( "mode", "bypassPermissions" ), ( "prompt", secondPrompt ) ]))
    }


unreachable : Main.Msg
unreachable =
    Main.ProjectsLoaded (Err "Cannot reach the server")


boardCheckFailed : Main.Msg
boardCheckFailed =
    Main.BoardLoaded Nothing (Err Http.NetworkError)


comeBack : Main.Msg
comeBack =
    Main.VisibilityChanged Browser.Events.Visible


secondLanded : Main.Msg
secondLanded =
    Main.ChangeReplied "page-3:s1" (Sync.Landed 6)


listed : Main.Msg
listed =
    Main.ProjectsLoaded (Ok [ "docket", "shop" ])


pick : Main.Msg
pick =
    Main.AnswerPressed "c1" "8080"


pickLanded : Main.Msg
pickLanded =
    Main.ChangeReplied "page-1:1" (Sync.Landed 2)


landed : Main.Msg
landed =
    Main.ChangeReplied "page-1:s1" (Sync.Landed 5)


failed : Main.Msg
failed =
    Main.ChangeReplied "page-1:s1" Sync.Failed


refusal : String
refusal =
    "rex could not open the tab: no such session"


refused : Main.Msg
refused =
    Main.ChangeReplied "page-1:s1" (Sync.Refused refusal)


secondRefusal : String
secondRefusal =
    "rex could not create the session docket"


laterRefusal : String
laterRefusal =
    "rex did not answer in time"


secondRefused : Main.Msg
secondRefused =
    Main.ChangeReplied "page-3:s1" (Sync.Refused secondRefusal)


thirdRefused : Main.Msg
thirdRefused =
    Main.ChangeReplied "page-6:s1" (Sync.Refused laterRefusal)


resubmitLanded : Main.Msg
resubmitLanded =
    Main.ChangeReplied "page-2:s1" (Sync.Landed 7)


resubmitRefused : Main.Msg
resubmitRefused =
    Main.ChangeReplied "page-2:s1" (Sync.Refused laterRefusal)


emptied : Main.Msg
emptied =
    Main.StartPromptTyped ""


{-| The owner empties the first prompt, closes the form with Esc and opens it.
-}
movedOn : List Main.Msg
movedOn =
    [ emptied, Main.EscapePressed, Main.StartOpened, listed ]


boardOf : Int -> List Board.Session -> Board.Board
boardOf seq sessions =
    { notifications = Nothing, undo = Nothing, seq = seq, home = "", prefixes = [], units = [], sessions = sessions }


loaded : List Board.Session -> Main.Model
loaded sessions =
    apply [ Main.BoardLoaded Nothing (Ok (boardOf 1 sessions)) ] Fixtures.fresh


sentCard : Board.Card
sentCard =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    { card | status = Board.Sent, answer = "8080" }


linked : List Board.Card -> Board.Session
linked cards =
    { session = "s2", project = "/work/docket", cards = cards, waiting = Nothing, firstPrompt = Just prompt, landing = False, landNote = Nothing, closable = False, removed = False, ended = False, replacedBy = Nothing, idleSince = Nothing }


landing : List Board.Card -> Board.Session
landing cards =
    let
        session : Board.Session
        session =
            linked cards
    in
    { session | landing = True }


noted : String -> Board.Session
noted note =
    let
        session : Board.Session
        session =
            linked []
    in
    { session | landNote = Just note }



-- REQUESTS AND STORAGE


type alias Post =
    { method : String
    , url : String
    , headers : List ( String, String )
    , body : Maybe (Result Decode.Error (Dict String String))
    }


body : String -> Result Decode.Error (Dict String String)
body firstPrompt =
    Ok (Dict.fromList [ ( "project", "docket" ), ( "mode", "auto" ), ( "prompt", firstPrompt ) ])


startPost : String -> String -> String -> Post
startPost page change firstPrompt =
    { method = "POST"
    , url = "/api/sessions/start"
    , headers = [ ( "Docket-Change", change ), ( "Docket-Page", page ) ]
    , body = Just (body firstPrompt)
    }


{-| The starts among the requests the message sets off.
-}
starts : Main.Model -> Main.Msg -> List Post
starts model msg =
    Main.requestsFor model msg
        |> List.filter (\r -> r.url == "/api/sessions/start")
        |> List.map
            (\r ->
                { method = r.method
                , url = r.url
                , headers = List.sort r.headers
                , body = Maybe.map (Decode.decodeValue (Decode.dict Decode.string)) r.body
                }
            )


{-| How many ticks it takes until one sends the start, and what it sends; gives
up after 20 with nothing.
-}
ticksToStart : Main.Model -> ( Int, List Post )
ticksToStart model =
    tickFrom 1 model


tickFrom : Int -> Main.Model -> ( Int, List Post )
tickFrom n model =
    let
        sent : List Post
        sent =
            starts model Main.RetryTicked
    in
    if List.isEmpty sent && n < 20 then
        tickFrom (n + 1) (apply [ Main.RetryTicked ] model)

    else
        ( n, sent )


{-| The waits and sends that follow each of this many failed attempts.
-}
retriesAlong : Int -> Main.Model -> List ( Int, List Post )
retriesAlong attempts model =
    List.range 1 attempts
        |> List.foldl (\_ -> retryOnce) ( model, [] )
        |> Tuple.second
        |> List.reverse


{-| Fails the attempt on its way and ticks up to the next send: the page that
sent it, and this wait and send ahead of the earlier ones.
-}
retryOnce : ( Main.Model, List ( Int, List Post ) ) -> ( Main.Model, List ( Int, List Post ) )
retryOnce ( model, earlier ) =
    let
        down : Main.Model
        down =
            apply [ failed ] model

        ( wait, sent ) =
            ticksToStart down
    in
    ( apply (List.repeat wait Main.RetryTicked) down, ( wait, sent ) :: earlier )


{-| The writes to the page's storage that a message causes, as "add <id>" or
"remove <id>".
-}
writesOf : Main.Msg -> Main.Model -> List String
writesOf msg model =
    Main.unsentWritesFor model msg
        |> List.map named


named : Encode.Value -> String
named value =
    Decode.decodeValue
        (Decode.oneOf
            [ Decode.map (\change -> "add " ++ change) (Decode.at [ "add", "id" ] Decode.string)
            , Decode.map (\change -> "replace " ++ change) (Decode.at [ "replace", "id" ] Decode.string)
            , Decode.map (\change -> "remove " ++ change) (Decode.field "remove" Decode.string)
            ]
        )
        value
        |> Result.withDefault (Encode.encode 0 value)



-- THE VIEW


viewing : Main.Model -> Query.Single Main.Msg
viewing model =
    Main.view model |> Query.fromHtml


form : Main.Model -> Query.Single Main.Msg
form =
    viewing >> Query.find [ id "start-box" ]


choices : String -> Query.Single msg -> Query.Multiple msg
choices name =
    Query.findAll [ tag "input", attribute (Html.Attributes.type_ "radio"), attribute (Html.Attributes.name name) ]


valued : String -> Selector
valued value =
    attribute (Html.Attributes.value value)


dataPart : String -> Selector
dataPart name =
    attribute (Html.Attributes.attribute "data-part" name)


dataPiece : String -> Selector
dataPiece name =
    attribute (Html.Attributes.attribute "data-piece" name)


buttonMarked : Query.Single msg -> Expectation
buttonMarked =
    Query.find [ id "start-button" ]
        >> Query.find [ dataPart "unsent" ]
        >> Query.has [ exactText "Not sent yet" ]


buttonUnmarked : Query.Single msg -> Expectation
buttonUnmarked =
    Query.find [ id "start-button" ]
        >> Expect.all [ Query.has [ id "start-button" ], Query.hasNot [ dataPart "unsent" ] ]


cardUnmarked : String -> Query.Single msg -> Expectation
cardUnmarked card =
    Query.find [ id ("card-" ++ card) ]
        >> Expect.all [ Query.has [ id ("card-" ++ card) ], Query.hasNot [ dataPart "unsent" ] ]


{-| The form holding the filled-in start, frozen, with no refusal.
-}
frozen : Main.Model -> Expectation
frozen =
    Expect.all
        [ frozenHolding "docket" "auto" prompt
        , form >> Query.hasNot [ dataPart "refused" ]
        ]


{-| The form offering the two listed projects and holding this start, nothing on
it to be changed or sent, marked as not sent yet.
-}
frozenHolding : String -> String -> String -> Main.Model -> Expectation
frozenHolding project mode firstPrompt =
    form
        >> Expect.all
            [ choices "start-project"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.has [ disabled True ])
                    ]
            , choices "start-mode"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.has [ disabled True ])
                    ]
            , Query.find [ valued project ] >> Query.has [ checked True ]
            , Query.find [ valued mode ] >> Query.has [ checked True ]
            , Query.find [ id "start-prompt" ] >> Query.has [ valued firstPrompt, disabled True ]
            , Query.find [ id "start-submit" ] >> Query.has [ disabled True ]
            , Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
            ]


{-| The form naming the project docket as the chosen one, not to be changed.
-}
showsWaitingProject : Main.Model -> Expectation
showsWaitingProject =
    form
        >> Expect.all
            [ Query.find [ valued "docket" ] >> Query.has [ checked True, disabled True ]
            , Query.has [ exactText "docket" ]
            ]


offersBothProjects : Main.Model -> Expectation
offersBothProjects =
    form
        >> choices "start-project"
        >> Expect.all
            [ Query.count (Expect.equal 2)
            , Query.index 0 >> Query.has [ valued "docket", checked True ]
            , Query.index 1 >> Query.has [ valued "shop" ]
            ]


{-| The form holding the filled-in start and this refusal, open to changes.
-}
editableWith : String -> Main.Model -> Expectation
editableWith why =
    editableHolding "docket" "auto" prompt why


{-| The form holding the other tab's start and its refusal, open to changes.
-}
secondGivenBack : Main.Model -> Expectation
secondGivenBack =
    editableHolding "shop" "bypassPermissions" secondPrompt secondRefusal


{-| The form holding this start under this refusal, open to changes.
-}
editableHolding : String -> String -> String -> String -> Main.Model -> Expectation
editableHolding project mode firstPrompt why =
    form
        >> Expect.all
            [ Query.find [ dataPart "refused" ] >> Query.has [ text why ]
            , choices "start-project"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.hasNot [ disabled True ])
                    ]
            , choices "start-mode"
                >> Expect.all
                    [ Query.count (Expect.equal 2)
                    , Query.each (Query.hasNot [ disabled True ])
                    ]
            , Query.find [ valued project ] >> Query.has [ checked True ]
            , Query.find [ valued mode ] >> Query.has [ checked True ]
            , Query.find [ id "start-prompt" ] >> Expect.all [ Query.has [ valued firstPrompt ], Query.hasNot [ disabled True ] ]
            , Query.find [ id "start-submit" ] >> Expect.all [ Query.has [ id "start-submit" ], Query.hasNot [ disabled True ] ]
            , Query.hasNot [ dataPart "unsent" ]
            ]


keyIn : String -> String -> Encode.Value
keyIn key tagName =
    Encode.object
        [ ( "key", Encode.string key )
        , ( "target"
          , Encode.object [ ( "tagName", Encode.string tagName ), ( "isContentEditable", Encode.bool False ) ]
          )
        ]
