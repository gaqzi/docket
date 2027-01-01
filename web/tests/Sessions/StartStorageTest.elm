module Sessions.StartStorageTest exposing (bothRefused, suite)

{-| The starts that outlast a reload, and the order of several of them.
-}

import Backlog.BacklogSection as BacklogSection
import Dict
import Expect exposing (Expectation)
import Http
import Json.Encode as Encode
import Main
import Page.Page as Page
import Sessions.StartFixtures exposing (Post, asStored, bothProjects, buttonMarked, buttonUnmarked, choices, editableHolding, editableWith, emptied, filled, flagsHolding, form, formTick, frozen, frozenHolding, landed, listed, listing, movedOn, named, prompt, refusal, refused, reload, reloaded, reportOf, restoredFrom, secondRefusal, secondRefused, selected, sentTick, start, startPost, starts, storageAfter, storageAtLoad, storedStart, tickAlpha, tickDirenv, ticksToStart, toggleAdvanced, unreachable, valued, writesOf)
import Sessions.StartForm as StartForm
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (checked, containing, disabled, exactText, id, tag, text)
import TestPage exposing (apply, flags, viewing)
import TestQuery exposing (dataPart, dataPiece)


suite : Test
suite =
    describe "StartStorage"
        [ reloading
        , waitingProject
        , severalStored
        , heldRefusals
        , restoredPages
        , heldLines
        , theTick
        ]


reloading : Test
reloading =
    describe "a reload with a start not confirmed"
        [ test "posts it again under its change id, from the new page" <|
            \_ ->
                starts reloaded Page.Started
                    |> Expect.equal [ startPost "page-2" "page-1:s1" prompt ]
        , test "hides the form and marks the button" <|
            \_ ->
                viewing reloaded
                    |> Expect.all [ Query.hasNot [ id "start-box" ], buttonMarked ]
        , test "the button shows the form frozen with the stored start, and a submit posts nothing" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartOpened, listed ] reloaded
                    |> Expect.all
                        [ frozen
                        , \m -> Main.requestsFor m (Page.StartFormMsg StartForm.StartSubmitted) |> Expect.equal []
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
                    postedFromStorageAfter : List Page.Msg -> List Post
                    postedFromStorageAfter msgs =
                        starts (reload "page-2" (storageAfter msgs filled [])) Page.Started
                in
                ( postedFromStorageAfter [ Page.StartFormMsg StartForm.StartSubmitted ]
                , postedFromStorageAfter [ Page.StartFormMsg StartForm.StartSubmitted, Page.ReloadPressed ]
                )
                    |> Expect.equal
                        ( [ startPost "page-2" "page-1:s1" prompt ]
                        , [ startPost "page-2" "page-1:s1" prompt ]
                        )
        , test "a press of the bottom line's Reload button posts nothing itself, and the page loaded anew posts the waiting start once" <|
            \_ ->
                let
                    lineShown : List Page.Msg
                    lineShown =
                        [ Page.StartFormMsg StartForm.StartSubmitted, boardCheckFailed, boardCheckFailed ]
                in
                apply lineShown filled
                    |> Expect.all
                        [ viewing
                            >> Query.find [ dataPiece "sync" ]
                            >> Query.find [ tag "button" ]
                            >> Event.simulate Event.click
                            >> Event.expect Page.ReloadPressed
                        , \m -> starts m Page.ReloadPressed |> Expect.equal []
                        , \_ ->
                            starts (reload "page-2" (storageAfter (lineShown ++ [ Page.ReloadPressed ]) filled [])) Page.Started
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
                [ ( "after a reload, before the list arrives", apply [ Page.StartFormMsg StartForm.StartOpened ] reloaded )
                , ( "after a reload, when the list cannot be fetched", apply [ Page.StartFormMsg StartForm.StartOpened, unreachable ] reloaded )
                , ( "after a reload, when the list is empty", apply [ Page.StartFormMsg StartForm.StartOpened, listing [] "" ] reloaded )
                , ( "after a reload, when the list lacks it", apply [ Page.StartFormMsg StartForm.StartOpened, listing [ "shop" ] "" ] reloaded )
                , ( "when a later list lacks it", apply [ Page.StartFormMsg StartForm.StartSubmitted, Page.EscapePressed, Page.StartFormMsg StartForm.StartOpened, listing [ "shop" ] "" ] filled )
                ]
            )
        , describe "a list already held is kept when fetching it again fails"
            (List.map
                (\( name, msgs, stillHeld ) ->
                    test name <|
                        \_ ->
                            apply (msgs ++ [ Page.StartFormMsg StartForm.StartClosed, Page.StartFormMsg StartForm.StartOpened, unreachable ]) filled
                                |> stillHeld
                )
                [ ( "on a form not yet submitted", [], offersBothProjects )
                , ( "on a waiting form", [ Page.StartFormMsg StartForm.StartSubmitted ], frozen )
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
                                    [ \m -> starts m Page.Started |> Expect.equal [ startPost "page-2" "page-1:s1" prompt ]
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
                        [ apply [ Page.StartFormMsg StartForm.StartClosed ] >> viewing >> buttonMarked
                        , apply [ Page.StartFormMsg StartForm.StartOpened, listed ] >> frozenHolding "shop" "bypassPermissions" secondPrompt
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
                                    [ apply (List.map (StartForm.StartPromptTyped >> Page.StartFormMsg) typed) >> editableHolding "docket" "auto" left refusal
                                    , \m ->
                                        storageAfter (List.map (StartForm.StartPromptTyped >> Page.StartFormMsg) typed) m heldStorage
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
                            apply [ Page.StartFormMsg (StartForm.StartPromptTyped left) ] bothRefused
                                |> Expect.all
                                    [ writesOf close >> Expect.equal []
                                    , apply [ close ] >> writesOf (Page.StartFormMsg StartForm.StartOpened) >> Expect.equal [ "remove page-3:s1" ]
                                    , apply [ close, Page.StartFormMsg StartForm.StartOpened, listed ] >> secondGivenBack
                                    ]
                )
                [ ( "with Esc on an empty prompt", "", Page.EscapePressed )
                , ( "with Esc on a blank prompt", "  ", Page.EscapePressed )
                , ( "with its close button on an empty prompt", "", Page.StartFormMsg StartForm.StartClosed )
                , ( "with its close button on a blank prompt", "  ", Page.StartFormMsg StartForm.StartClosed )
                ]
            )
        , test "submitting the first shows it alone while it is sent, and its confirmation brings the second" <|
            \_ ->
                bothRefused
                    |> Expect.all
                        [ writesOf (Page.StartFormMsg StartForm.StartSubmitted) >> Expect.equal [ "add page-2:s1" ]
                        , apply [ Page.StartFormMsg StartForm.StartSubmitted ] >> frozen
                        , apply [ Page.StartFormMsg StartForm.StartSubmitted ] >> writesOf resubmitLanded >> List.sort >> Expect.equal [ "remove page-2:s1", "remove page-3:s1" ]
                        , apply [ Page.StartFormMsg StartForm.StartSubmitted, resubmitLanded ] >> secondGivenBack
                        ]
        , test "a refusal of the submitted one brings the older second first, then the submitted one with its new reason" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted ] bothRefused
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
                                    [ writesOf (Page.StartFormMsg StartForm.StartOpened) >> Expect.equal []
                                    , apply [ Page.StartFormMsg StartForm.StartOpened, listed ] >> editableHolding "docket" "auto" prompt refusal
                                    ]
                )
                [ ( "with Esc on a prompt with text", Page.EscapePressed )
                , ( "with its close button on a prompt with text", Page.StartFormMsg StartForm.StartClosed )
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
                            starts m Page.Started
                                |> Expect.equal [ { secondPost | headers = [ ( "Docket-Change", "page-3:s1" ), ( "Docket-Page", "page-4" ) ] } ]
                        , apply [ Page.StartFormMsg StartForm.StartOpened, listed ] >> frozenHolding "shop" "bypassPermissions" secondPrompt
                        , apply [ Page.StartFormMsg StartForm.StartOpened, listed ] >> form >> Query.hasNot [ dataPart "refused" ]
                        , apply [ secondLanded, listed ] >> editableWith refusal
                        ]
        , test "a reload with none waiting shows the form at once on the oldest held start, editable, sends nothing and keeps the later one held" <|
            \_ ->
                reload "page-4" twoHeld
                    |> Expect.all
                        [ form >> Query.find [ id "start-prompt" ] >> Query.has [ valued secondPrompt ]
                        , apply [ listed ] >> secondGivenBack
                        , \m -> starts m Page.Started |> Expect.equal []
                        , ticksToStart >> Tuple.second >> Expect.equal []
                        , viewing >> buttonUnmarked
                        , apply (listed :: movedOn) >> editableHolding "shop" "auto" thirdPrompt laterRefusal
                        ]
        , describe "the writes to storage made at load remove only a held start the form shows"
            (List.map
                (\( name, given, written ) ->
                    test name <|
                        \_ ->
                            Page.unsentWritesAtStart given
                                |> List.map named
                                |> Expect.equal written
                )
                [ ( "held starts and none waiting: the oldest, which is shown", flagsHolding "page-4" twoHeld, [ "remove page-3:s1" ] )
                , ( "a report's page: none", { flags | page = "page-4", report = Just "r1", unsent = Just (asStored twoHeld) }, [] )
                , ( "the style guide: none", { flags | page = "page-4", view = "style-guide", unsent = Just (asStored twoHeld) }, [] )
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
                            Main.requestsFor model Page.Started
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
                restoredFrom (apply [ Page.StartFormMsg StartForm.StartSubmitted ] filled)
                    |> Expect.all
                        [ frozen
                        , ticksToStart >> Tuple.second >> Expect.equal []
                        ]
        , test "draws a refused form with its refusal" <|
            \_ ->
                restoredFrom (apply [ Page.StartFormMsg StartForm.StartSubmitted, refused ] filled)
                    |> editableWith refusal
        , test "leaves a start in storage alone" <|
            \_ ->
                Main.init { flags | page = "page-2", report = Just "r1", unsent = storedStart }
                    |> Tuple.first
                    |> (\m -> starts m Page.Started)
                    |> Expect.equal []
        , describe "loading a report with no start writes nothing to storage for a start"
            (List.map
                (\( name, model ) ->
                    test name <|
                        \_ ->
                            writesOf (Page.ReportLoaded (reportOf start)) model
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
                                    [ writesOf (Page.StartFormMsg StartForm.StartOpened) >> Expect.equal []
                                    , apply [ Page.StartFormMsg StartForm.StartOpened, listed ] >> secondGivenBack
                                    ]
                )
                [ ( "closed with Esc", Page.EscapePressed )
                , ( "closed with its close button", Page.StartFormMsg StartForm.StartClosed )
                ]
            )
        ]


heldLines : Test
heldLines =
    describe "a refused start held back"
        [ describe "has its own line on the open form, whatever else is on it"
            (List.map
                (\( name, model, lines ) ->
                    test name <|
                        \_ ->
                            model
                                |> heldReads lines
                )
                [ ( "none held", apply [ Page.StartFormMsg StartForm.StartSubmitted, refused ] filled, [] )
                , ( "under another refused start", bothRefused, [ "A start in shop was refused: " ++ secondRefusal ] )
                , ( "while another start waits", apply [ Page.StartFormMsg StartForm.StartSubmitted ] bothRefused, [ "A start in shop was refused: " ++ secondRefusal ] )
                , ( "while a queued start waits", apply [ refused, listed ] twoReloaded, [ "A start in docket was refused: " ++ refusal ] )
                , ( "on a form opened from a selection", apply [ Page.TabOpened "backlog", bothProjects, tickAlpha "al-1", Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ] bothRefused, [ "A start in shop was refused: " ++ secondRefusal ] )
                , ( "two held"
                  , apply [ refused, listed, secondRefused, thirdRefused ] (reload "page-2" threeStored)
                  , [ "A start in shop was refused: " ++ secondRefusal, "A start in shop was refused: " ++ laterRefusal ]
                  )
                ]
            )
        , describe "is not taken back over typed text when the form is opened"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply ([ Page.TabOpened "backlog", bothProjects, tickAlpha "al-1", Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ] ++ msgs) bothRefused
                                |> Expect.all
                                    [ writesOf (Page.StartFormMsg StartForm.StartOpened) >> Expect.equal []
                                    , apply [ Page.StartFormMsg StartForm.StartOpened, listed ]
                                        >> Expect.all
                                            [ form >> Query.find [ id "start-prompt" ] >> Query.has [ valued prompt ]
                                            , heldReads [ "A start in shop was refused: " ++ secondRefusal ]
                                            ]
                                    ]
                )
                [ ( "closed with Esc", [ Page.EscapePressed ] )
                , ( "closed with its close button", [ Page.StartFormMsg StartForm.StartClosed ] )
                , ( "left open", [] )
                ]
            )
        ]



-- SELECTIONS


{-| The open form shows these lines of held starts and no others.
-}
heldReads : List String -> Page.Model -> Expectation
heldReads lines =
    form
        >> Expect.all
            ((Query.findAll [ dataPart "held" ] >> Query.count (Expect.equal (List.length lines)))
                :: List.map
                    (\line -> Query.has [ containing [ dataPart "held", containing [ exactText line ] ] ])
                    lines
            )



-- PAGES AND MESSAGES


{-| The page reloaded with the filled start in storage and, after it, one that
another tab submitted.
-}
twoReloaded : Page.Model
twoReloaded =
    reload "page-2" twoStored


twoStored : List Encode.Value
twoStored =
    (Main.unsentWritesFor filled (Page.StartFormMsg StartForm.StartSubmitted)
        ++ submittedInTab "page-3" "shop" "bypassPermissions" secondPrompt
    )
        |> List.foldl TestPage.storageWrite []


{-| The two stored starts and, after them, one of a third tab.
-}
threeStored : List Encode.Value
threeStored =
    submittedInTab "page-6" "shop" "auto" thirdPrompt
        |> List.foldl TestPage.storageWrite twoStored


{-| The writes of another tab that submits this start.
-}
submittedInTab : String -> String -> String -> String -> List Encode.Value
submittedInTab page project mode firstPrompt =
    let
        tab : Page.Model
        tab =
            Main.init { flags | page = page }
                |> Tuple.first
                |> apply
                    [ Page.StartFormMsg StartForm.StartOpened
                    , listed
                    , Page.StartFormMsg (StartForm.StartProjectPicked project)
                    , Page.StartFormMsg (StartForm.StartModePicked mode)
                    , Page.StartFormMsg (StartForm.StartPromptTyped firstPrompt)
                    ]
    in
    Main.unsentWritesFor tab (Page.StartFormMsg StartForm.StartSubmitted)


{-| Storage with two refused starts held and none waiting: the second tab's and,
after it, the third's.
-}
twoHeld : List Encode.Value
twoHeld =
    storageAfter [ refused, secondRefused, thirdRefused ] (reload "page-2" threeStored) threeStored


{-| Both stored starts refused: the first given back, the second held.
-}
bothRefused : Page.Model
bothRefused =
    apply [ refused, listed, secondRefused ] twoReloaded


{-| What storage holds once both are refused.
-}
heldStorage : List Encode.Value
heldStorage =
    storageAfter [ refused, secondRefused ] twoReloaded twoStored


{-| The page reloaded with a refused start held and none waiting.
-}
heldOnly : Page.Model
heldOnly =
    reload "page-4" heldStorage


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
    , body = Just (Ok (Dict.fromList [ ( "project", "shop" ), ( "mode", "bypassPermissions" ), ( "model", "sonnet" ), ( "prompt", secondPrompt ) ]))
    }


boardCheckFailed : Page.Msg
boardCheckFailed =
    TestPage.boardLoadedWith Nothing (Err Http.NetworkError)


secondLanded : Page.Msg
secondLanded =
    TestPage.replyLanded "page-3:s1" 6


laterRefusal : String
laterRefusal =
    "rex did not answer in time"


thirdRefused : Page.Msg
thirdRefused =
    TestPage.replyRefused "page-6:s1" laterRefusal


resubmitLanded : Page.Msg
resubmitLanded =
    TestPage.replyLanded "page-2:s1" 7


resubmitRefused : Page.Msg
resubmitRefused =
    TestPage.replyRefused "page-2:s1" laterRefusal



-- THE VIEW


{-| The form naming the project docket as the chosen one, not to be changed.
-}
showsWaitingProject : Page.Model -> Expectation
showsWaitingProject =
    form
        >> Expect.all
            [ Query.find [ valued "docket" ] >> Query.has [ checked True, disabled True ]
            , Query.has [ exactText "docket" ]
            ]


offersBothProjects : Page.Model -> Expectation
offersBothProjects =
    form
        >> choices "start-project"
        >> Expect.all
            [ Query.count (Expect.equal 2)
            , Query.index 0 >> Query.has [ valued "docket", checked True ]
            , Query.index 1 >> Query.has [ valued "shop" ]
            ]


{-| The form holding the other tab's start and its refusal, open to changes.
-}
secondGivenBack : Page.Model -> Expectation
secondGivenBack =
    editableHolding "shop" "bypassPermissions" secondPrompt secondRefusal


theTick : Test
theTick =
    let
        sent : List Encode.Value
        sent =
            storageAfter [ tickDirenv, Page.StartFormMsg StartForm.StartSubmitted ] filled []

        shown : Page.Model -> Page.Model
        shown =
            apply [ Page.StartFormMsg StartForm.StartOpened, listed ]
    in
    describe "the tick Start without direnv"
        [ test "is kept by a refused start the form takes back" <|
            \_ ->
                apply [ tickDirenv, Page.StartFormMsg StartForm.StartSubmitted, refused ] filled
                    |> formTick True
        , test "is kept by a waiting start restored after a reload, which sends it" <|
            \_ ->
                reload "page-2" sent
                    |> Expect.all
                        [ shown >> formTick True
                        , sentTick Page.Started >> Expect.equal [ Ok True ]
                        ]
        , test "is kept by a refused start on beads restored after a reload" <|
            \_ ->
                storageAfter [ tickDirenv, Page.StartFormMsg StartForm.StartSubmitted, refused ] selected []
                    |> reload "page-2"
                    |> shown
                    |> formTick True
        , test "is unticked on a start stored without it" <|
            \_ ->
                reload "page-2"
                    [ Encode.object
                        [ ( "id", Encode.string "page-1:s1" )
                        , ( "start"
                          , Encode.object
                                [ ( "project", Encode.string "docket" )
                                , ( "mode", Encode.string "auto" )
                                , ( "prompt", Encode.string prompt )
                                ]
                          )
                        ]
                    ]
                    |> shown
                    |> apply [ toggleAdvanced ]
                    |> formTick False
        , test "is on the form of a restored report" <|
            \_ ->
                restoredFrom (apply [ tickDirenv ] filled)
                    |> formTick True
        , test "is in sight, unticked, on the form of a report filed with Advanced open" <|
            \_ ->
                restoredFrom (apply [ toggleAdvanced ] filled)
                    |> formTick False
        ]
