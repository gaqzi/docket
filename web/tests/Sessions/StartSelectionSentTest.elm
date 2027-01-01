module Sessions.StartSelectionSentTest exposing (suite)

{-| A start on ticked beads: sent, refused and kept in storage.
-}

import Backlog.BacklogSection as BacklogSection
import Dict exposing (Dict)
import Expect exposing (Expectation)
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Page.Page as Page
import Sessions.StartFixtures exposing (backlogOf, bothProjects, box, boxIs, buttonReads, choices, editableWith, emptied, failed, filled, flagsHolding, form, frozenHolding, landed, listed, listedProject, movedOn, postOf, posted, prompt, promptWithBoth, refusal, refused, reload, reloaded, restoredFrom, secondRefusal, secondRefused, selected, selectionHolding, starts, storageAfter, storageAtLoad, tick, tickAlpha, ticksToStart, valued, writesOf)
import Sessions.StartForm as StartForm
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (checked, disabled, exactText, id)
import TestPage exposing (apply, flags)
import TestQuery exposing (dataPart)


suite : Test
suite =
    describe "StartSelectionSent"
        [ selectionStarts
        , selectionRefused
        , selectionStored
        ]


selectionStarts : Test
selectionStarts =
    describe "a submitted start on ticked beads"
        [ test "is frozen on its project with the owner's text, without the Beads line" <|
            \_ ->
                submitted
                    |> frozenSelection
        , test "keeps the ids it was submitted with, whatever is ticked while it waits" <|
            \_ ->
                apply [ failed, tickAlpha "al-3", tickAlpha "al-1" ] submitted
                    |> Expect.all
                        [ buttonReads "Start work on selected (2)" False
                        , box "alpha" "al-1" >> boxIs False False
                        , box "alpha" "al-3" >> boxIs True False
                        , ticksToStart >> Expect.equal ( 1, [ postOf "page-1" "page-1:s1" "alpha" promptWithBoth ] )
                        ]
        , describe "Start work on selected posts nothing and shows the waiting form, still frozen"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs submitted
                                |> Expect.all
                                    [ \m -> Main.requestsFor m (Page.BacklogSectionMsg BacklogSection.SelectionStartPressed) |> Expect.equal []
                                    , writesOf (Page.BacklogSectionMsg BacklogSection.SelectionStartPressed) >> Expect.equal []
                                    , apply [ Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ] >> frozenSelection
                                    ]
                )
                [ ( "with the form shown", [] )
                , ( "with the form hidden", [ Page.EscapePressed ] )
                , ( "with other beads ticked meanwhile", [ tickAlpha "al-1", tickAlpha "al-2", tick "beta" "be-1" ] )
                ]
            )
        , test "Start work on selected shows a waiting plain start as it is" <|
            \_ ->
                apply [ Page.StartFormMsg StartForm.StartSubmitted, Page.EscapePressed, Page.TabOpened "backlog", bothProjects, tickAlpha "al-1", Page.BacklogSectionMsg BacklogSection.SelectionStartPressed, listed ] filled
                    |> frozenHolding "docket" "auto" prompt
        , test "Start work on selected on a plain start still waiting after a reload asks for the projects, and posts and stores nothing" <|
            \_ ->
                apply [ Page.TabOpened "backlog", bothProjects, tickAlpha "al-1" ] reloaded
                    |> Expect.all
                        [ \m ->
                            Main.requestsFor m (Page.BacklogSectionMsg BacklogSection.SelectionStartPressed)
                                |> List.map (\r -> ( ( r.method, r.url ), ( r.headers, r.body ) ))
                                |> Expect.equal [ ( ( "GET", "/api/projects" ), ( [ ( "Docket-Page", "page-2" ) ], Nothing ) ) ]
                        , writesOf (Page.BacklogSectionMsg BacklogSection.SelectionStartPressed) >> Expect.equal []
                        ]
        , test "once confirmed, unticks the beads it sent and leaves one ticked since" <|
            \_ ->
                apply [ tickAlpha "al-3", landed ] submitted
                    |> Expect.all
                        [ buttonReads "Start work on selected (1)" False
                        , box "alpha" "al-1" >> boxIs False False
                        , box "alpha" "al-2" >> boxIs False False
                        , box "alpha" "al-3" >> boxIs True False
                        ]
        , test "a confirmed plain start leaves the ticks" <|
            \_ ->
                apply [ Page.TabOpened "backlog", bothProjects, tickAlpha "al-1", Page.StartFormMsg StartForm.StartSubmitted, landed ] filled
                    |> buttonReads "Start work on selected (1)" False
        ]


selectionRefused : Test
selectionRefused =
    describe "a start on ticked beads that docket refused"
        [ test "shows the reason, the project with no picker, and the text without the Beads line, and keeps the ticks" <|
            \_ ->
                refusedSelection
                    |> Expect.all
                        [ refusedHolding
                        , buttonReads "Start work on selected (2)" False
                        ]
        , describe "keeps the project and ids it was submitted with, and posts one Beads line"
            (List.map
                (\( name, msgs ) ->
                    test name <|
                        \_ ->
                            apply msgs submitted
                                |> Expect.all
                                    [ refusedHolding
                                    , posted "page-1" "alpha" promptWithBoth
                                    ]
                )
                [ ( "with nothing changed", [ refused ] )
                , ( "with a bead ticked while it waited", [ tickAlpha "al-3", refused ] )
                , ( "with another bead ticked", [ refused, tickAlpha "al-3" ] )
                , ( "with a bead unticked", [ refused, tickAlpha "al-1" ] )
                , ( "with the ticks moved to another project", [ refused, tickAlpha "al-1", tickAlpha "al-2", tick "beta" "be-1" ] )
                , ( "with its beads no longer listed", [ refused, backlogOf [ listedProject "alpha" [ "al-3" ] ] ] )
                , ( "closed and opened by Start a session", [ refused, tickAlpha "al-3", Page.StartFormMsg StartForm.StartClosed, Page.StartFormMsg StartForm.StartOpened, listed ] )
                ]
            )
        , describe "Start work on selected puts the beads ticked now on the form, drops the refusal and keeps text and mode"
            (List.map
                (\( name, model ) ->
                    test name <|
                        \_ ->
                            apply [ tick "beta" "be-1", Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ] model
                                |> Expect.all
                                    [ selectionHolding "beta" prompt
                                    , form >> Query.find [ valued "auto" ] >> Query.has [ checked True ]
                                    , form >> Query.hasNot [ dataPart "refused" ]
                                    , posted "page-1" "beta" (prompt ++ "\n\nBeads: be-1")
                                    ]
                )
                [ ( "over a refused selection", apply [ tickAlpha "al-1", tickAlpha "al-2" ] refusedSelection )
                , ( "over a refused plain start", apply [ Page.StartFormMsg StartForm.StartSubmitted, refused, Page.TabOpened "backlog", bothProjects ] filled )
                ]
            )
        ]


selectionStored : Test
selectionStored =
    describe "a start on ticked beads kept in storage"
        [ describe "stores the ids beside the owner's text, and none for a plain start"
            (List.map
                (\( name, model, fields ) ->
                    test name <|
                        \_ ->
                            Main.unsentWritesFor model (Page.StartFormMsg StartForm.StartSubmitted)
                                |> List.map (Decode.decodeValue addedStart)
                                |> Expect.equal [ Ok ( "page-1:s1", Dict.fromList fields ) ]
                )
                [ ( "on ticked beads"
                  , selected
                  , [ ( "project", [ "alpha" ] ), ( "mode", [ "auto" ] ), ( "model", [ "sonnet" ] ), ( "prompt", [ prompt ] ), ( "beads", [ "al-1", "al-2" ] ) ]
                  )
                , ( "plain"
                  , filled
                  , [ ( "project", [ "docket" ] ), ( "mode", [ "auto" ] ), ( "model", [ "sonnet" ] ), ( "prompt", [ prompt ] ) ]
                  )
                ]
            )
        , test "after a reload while waiting, posts the ids again and shows the form without the Beads line" <|
            \_ ->
                reload "page-2" (storageAfter [ Page.StartFormMsg StartForm.StartSubmitted ] selected [])
                    |> Expect.all
                        [ \m -> starts m Page.Started |> Expect.equal [ postOf "page-2" "page-1:s1" "alpha" promptWithBoth ]
                        , apply [ Page.StartFormMsg StartForm.StartOpened, listed ] >> frozenSelection
                        ]
        , test "after a reload, a refusal keeps the ids, whatever is ticked since" <|
            \_ ->
                reload "page-2" (storageAfter [ Page.StartFormMsg StartForm.StartSubmitted ] selected [])
                    |> apply [ refused, listed, Page.TabOpened "backlog", bothProjects, tickAlpha "al-3" ]
                    |> Expect.all
                        [ refusedHolding
                        , posted "page-2" "alpha" promptWithBoth
                        ]
        , test "a queued one is sent with its ids once the start ahead of it lands" <|
            \_ ->
                starts (reload "page-2" plainThenSelection) landed
                    |> Expect.equal [ postOf "page-2" "page-3:s1" "alpha" promptWithBoth ]
        , test "a held one keeps its ids through a reload" <|
            \_ ->
                reload "page-4" (storageAfter [ refused, secondRefused ] (reload "page-2" plainThenSelection) plainThenSelection)
                    |> apply [ listed ]
                    |> Expect.all
                        [ selectionHolding "alpha" prompt
                        , form >> Query.find [ dataPart "refused" ] >> Query.has [ exactText secondRefusal ]
                        , posted "page-4" "alpha" promptWithBoth
                        ]
        , test "a report's page draws the ticks and the waiting form" <|
            \_ ->
                restoredFrom submitted
                    |> Expect.all
                        [ frozenSelection
                        , buttonReads "Start work on selected (2)" False
                        , box "alpha" "al-1" >> boxIs True False
                        ]
        , test "a report's page keeps the refused form's ids" <|
            \_ ->
                restoredFrom refusedSelection
                    |> Expect.all
                        [ refusedHolding
                        , apply [ tickAlpha "al-3" ] >> posted "page-2" "alpha" promptWithBoth
                        ]
        , describe "a refused form survives reloads as it was submitted, and a reload posts nothing"
            (List.map
                (\( name, page, held ) ->
                    test name <|
                        \_ ->
                            reload page held
                                |> Expect.all
                                    [ refusedHolding
                                    , posted page "alpha" promptWithBoth
                                    , \m -> starts m Page.Started |> Expect.equal []
                                    , ticksToStart >> Tuple.second >> Expect.equal []
                                    , \_ -> Page.unsentWritesAtStart (flagsHolding page held) |> Expect.equal []
                                    ]
                )
                [ ( "one reload", "page-2", refusedStorage )
                , ( "a second reload", "page-3", storageAtLoad "page-2" refusedStorage )
                , ( "text typed and a mode picked since, neither submitted"
                  , "page-2"
                  , storageAfter [ Page.StartFormMsg (StartForm.StartPromptTyped "try again"), Page.StartFormMsg (StartForm.StartModePicked "bypassPermissions") ] refusedSelection refusedStorage
                  )
                , ( "other beads ticked and its own no longer listed since"
                  , "page-2"
                  , storageAfter [ tickAlpha "al-3", backlogOf [ listedProject "alpha" [ "al-3" ] ] ] refusedSelection refusedStorage
                  )
                , ( "closed and opened by Start a session since"
                  , "page-2"
                  , storageAfter [ Page.StartFormMsg StartForm.StartClosed, Page.StartFormMsg StartForm.StartOpened, listed ] refusedSelection refusedStorage
                  )
                ]
            )
        , describe "a refused form leaves storage when Start work on selected is pressed or it is submitted again"
            (List.map
                (\( name, ( model, msg ), written ) ->
                    test name <|
                        \_ ->
                            writesOf msg model
                                |> List.sort
                                |> Expect.equal written
                )
                [ ( "pressed on the page that was refused", ( refusedSelection, Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ), [ "remove page-1:s1" ] )
                , ( "pressed after a reload", ( refusedReloaded, Page.BacklogSectionMsg BacklogSection.SelectionStartPressed ), [ "remove page-1:s1" ] )
                , ( "submitted on the page that was refused", ( refusedSelection, Page.StartFormMsg StartForm.StartSubmitted ), [ "add page-1:s2", "remove page-1:s1" ] )
                , ( "submitted after a reload", ( refusedReloaded, Page.StartFormMsg StartForm.StartSubmitted ), [ "add page-2:s1", "remove page-1:s1" ] )
                ]
            )
        , test "a refused form closed on a blank prompt while another start is held makes way for that one, stays stored and comes back in its turn" <|
            \_ ->
                selectionOverHeld
                    |> Expect.all
                        [ \m ->
                            storageAfter [ emptied, Page.EscapePressed ] m selectionOverHeldStorage
                                |> reload "page-4"
                                |> selectionGivenBack "page-4"
                        , apply [ emptied, Page.EscapePressed ] >> writesOf (Page.StartFormMsg StartForm.StartOpened) >> Expect.equal [ "remove page-1:s1" ]
                        , apply [ emptied, Page.EscapePressed, Page.StartFormMsg StartForm.StartOpened, listed ] >> editableWith refusal
                        , apply [ emptied, Page.EscapePressed, Page.StartFormMsg StartForm.StartOpened, listed, emptied, Page.EscapePressed ]
                            >> writesOf (Page.StartFormMsg StartForm.StartOpened)
                            >> Expect.equal []
                        , apply ([ emptied, Page.EscapePressed, Page.StartFormMsg StartForm.StartOpened, listed ] ++ movedOn) >> selectionGivenBack "page-2"
                        ]
        , test "a report's page brings a refused form back in its turn too" <|
            \_ ->
                restoredFrom selectionOverHeld
                    |> apply ([ emptied, Page.EscapePressed, Page.StartFormMsg StartForm.StartOpened, listed ] ++ movedOn)
                    |> selectionGivenBack "page-2"
        , describe "a report's page leaves the live page's refused form in storage"
            (List.map
                (\( name, msg, written ) ->
                    test name <|
                        \_ ->
                            restoredFrom refusedSelection
                                |> writesOf msg
                                |> Expect.equal written
                )
                [ ( "when Start work on selected is pressed", Page.BacklogSectionMsg BacklogSection.SelectionStartPressed, [] )
                , ( "when it is submitted again", Page.StartFormMsg StartForm.StartSubmitted, [ "add page-2:s1" ] )
                ]
            )
        ]



-- SELECTIONS


submitted : Page.Model
submitted =
    apply [ Page.StartFormMsg StartForm.StartSubmitted ] selected


refusedSelection : Page.Model
refusedSelection =
    apply [ refused ] submitted


{-| Storage with a plain start and, after it, a start on al-1 and al-2 that
another tab submitted.
-}
plainThenSelection : List Encode.Value
plainThenSelection =
    let
        tab : Page.Model
        tab =
            Main.init { flags | page = "page-3", view = "backlog" }
                |> Tuple.first
                |> apply
                    [ bothProjects
                    , tickAlpha "al-1"
                    , tickAlpha "al-2"
                    , Page.BacklogSectionMsg BacklogSection.SelectionStartPressed
                    , Page.StartFormMsg (StartForm.StartModePicked "auto")
                    , Page.StartFormMsg (StartForm.StartPromptTyped prompt)
                    ]
    in
    (Main.unsentWritesFor filled (Page.StartFormMsg StartForm.StartSubmitted) ++ Main.unsentWritesFor tab (Page.StartFormMsg StartForm.StartSubmitted))
        |> List.foldl TestPage.storageWrite []


{-| What storage holds once the start on the selection is refused.
-}
refusedStorage : List Encode.Value
refusedStorage =
    storageAfter [ Page.StartFormMsg StartForm.StartSubmitted, refused ] selected []


{-| The page reloaded on the refused selection form, with al-3 ticked anew.
-}
refusedReloaded : Page.Model
refusedReloaded =
    reload "page-2" refusedStorage
        |> apply [ Page.TabOpened "backlog", bothProjects, tickAlpha "al-3" ]


{-| Both starts of plainThenSelection refused, the selection's first: its form is
shown and the plain start is held.
-}
selectionOverHeld : Page.Model
selectionOverHeld =
    reload "page-2" (List.reverse plainThenSelection)
        |> apply [ secondRefused, refused, listed ]


selectionOverHeldStorage : List Encode.Value
selectionOverHeldStorage =
    storageAfter [ secondRefused, refused ] (reload "page-2" (List.reverse plainThenSelection)) (List.reverse plainThenSelection)


{-| The refused selection form of selectionOverHeld, as this page submits it.
-}
selectionGivenBack : String -> Page.Model -> Expectation
selectionGivenBack page =
    Expect.all
        [ selectionHolding "alpha" prompt
        , form >> Query.find [ dataPart "refused" ] >> Query.has [ exactText secondRefusal ]
        , posted page "alpha" promptWithBoth
        ]


{-| The id and fields of the start a write adds, a text field as a list of one.
-}
addedStart : Decode.Decoder ( String, Dict String (List String) )
addedStart =
    Decode.map2 Tuple.pair
        (Decode.at [ "add", "id" ] Decode.string)
        (Decode.at [ "add", "start" ]
            (Decode.dict (Decode.oneOf [ Decode.list Decode.string, Decode.map List.singleton Decode.string ]))
        )


{-| The filled-in selection form, nothing on it to be changed or sent.
-}
frozenSelection : Page.Model -> Expectation
frozenSelection =
    Expect.all
        [ selectionHolding "alpha" prompt
        , form
            >> Expect.all
                [ choices "start-mode" >> Query.each (Query.has [ disabled True ])
                , Query.find [ valued "auto" ] >> Query.has [ checked True ]
                , Query.find [ id "start-prompt" ] >> Query.has [ disabled True ]
                , Query.find [ id "start-submit" ] >> Query.has [ disabled True ]
                , Query.find [ dataPart "unsent" ] >> Query.has [ exactText "Not sent yet" ]
                ]
        ]


{-| The filled-in selection form under docket's refusal, open to changes.
-}
refusedHolding : Page.Model -> Expectation
refusedHolding =
    Expect.all
        [ selectionHolding "alpha" prompt
        , form
            >> Expect.all
                [ Query.find [ dataPart "refused" ] >> Query.has [ exactText refusal ]
                , Query.find [ valued "auto" ] >> Query.has [ checked True ]
                , Query.find [ id "start-prompt" ] >> Query.hasNot [ disabled True ]
                , Query.find [ id "start-submit" ] >> Expect.all [ Query.has [ id "start-submit" ], Query.hasNot [ disabled True ] ]
                ]
        ]
