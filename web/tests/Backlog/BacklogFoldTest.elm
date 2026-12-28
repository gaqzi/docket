module Backlog.BacklogFoldTest exposing (suite)

import Backlog.BacklogFixtures exposing (alphaProject, ariaExpanded, backlogOf, betaProject, epic, inSection, item, listingProjects, nameLineReads, pressJ, ready, reportArrives, requested, restoring, toggleAlpha, without)
import Backlog.BacklogSection as BacklogSection
import Expect
import Html.Attributes
import Json.Decode as Decode
import Page.Page as Page
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, containing, exactText, id, tag)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart, dataPlace)
import Work.WorkSection as WorkSection


suite : Test
suite =
    describe "BacklogFold"
        [ folding
        ]


folding : Test
folding =
    describe "folding a project"
        [ test "a press on a project's name line sends BacklogProjectToggled with its folder" <|
            \_ ->
                viewing foldable
                    |> inSection 0
                    |> Query.find [ tag "button", dataPart "header" ]
                    |> Event.simulate Event.click
                    |> Event.expect toggleAlpha
        , describe "the name line is one button with the mark, the name and the count, folded or not"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listingProjects [ { alphaProject | beads = row.beads, error = row.error, readyError = row.readyError } ]
                                |> Expect.all
                                    [ viewing >> inSection 0 >> nameLineReads "▾" "true" "alpha" row.count
                                    , update toggleAlpha >> viewing >> inSection 0 >> nameLineReads "▸" "false" "alpha" row.count
                                    ]
                )
                [ { name = "several ready beads, an epic among them, are all counted", beads = ready (epic "al-e" "Sync" 1) :: List.map (\n -> ready (item ("al-" ++ String.fromInt n) 1)) (List.range 1 3) ++ List.map (\n -> item ("al-" ++ String.fromInt n) 1) (List.range 4 34), error = Nothing, readyError = Nothing, count = "35 beads, 4 ready" }
                , { name = "two beads with none ready say nothing of ready ones", beads = [ item "al-1" 1, item "al-2" 2 ], error = Nothing, readyError = Nothing, count = "2 beads" }
                , { name = "one bead is singular", beads = [ item "al-1" 1 ], error = Nothing, readyError = Nothing, count = "1 bead" }
                , { name = "one ready bead", beads = [ ready (item "al-1" 1) ], error = Nothing, readyError = Nothing, count = "1 bead, 1 ready" }
                , { name = "no beads", beads = [], error = Nothing, readyError = Nothing, count = "no beads" }
                , { name = "beads that could not be listed", beads = [], error = Just "bd could not list the beads: Error: database is locked", readyError = Nothing, count = "beads not listed" }
                , { name = "beads whose ready ones bd could not tell have no ready part", beads = [ ready (item "al-1" 1) ], error = Nothing, readyError = Just "bd could not tell which beads are ready: Error: database is locked", count = "1 bead" }
                ]
            )
        , describe "a folded project's section holds only its name line"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listingProjects [ row.project ]
                                |> Expect.all
                                    [ viewing >> inSection 0 >> Query.has [ row.hidden ]
                                    , update toggleAlpha
                                        >> viewing
                                        >> inSection 0
                                        >> Expect.all
                                            [ Query.children [] >> Query.count (Expect.equal 1)
                                            , Query.hasNot [ row.hidden ]
                                            ]
                                    ]
                )
                [ { name = "its beads are hidden", project = alphaProject, hidden = dataPart "bead" }
                , { name = "the sentence saying its beads could not be listed is hidden", project = { alphaProject | beads = [], error = Just "bd could not list the beads: Error: database is locked" }, hidden = dataPart "failure" }
                , { name = "the sentence saying bd could not tell the ready ones is hidden", project = { alphaProject | readyError = Just "bd could not tell which beads are ready: Error: database is locked" }, hidden = dataPart "failure" }
                , { name = "the line saying docket cannot start sessions there is hidden", project = { alphaProject | startAs = Nothing }, hidden = dataPart "cannot-start" }
                , { name = "the line saying there are no unclosed beads is hidden", project = { alphaProject | beads = [] }, hidden = containing [ exactText "No unclosed beads" ] }
                ]
            )
        , test "folding one project leaves the next one unfolded with its beads" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> viewing
                    |> inSection 1
                    |> Expect.all
                        [ nameLineReads "▾" "true" "beta" "1 bead"
                        , Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a second press unfolds the project with its beads" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> update toggleAlpha
                    |> viewing
                    |> inSection 0
                    |> Expect.all
                        [ nameLineReads "▾" "true" "alpha" "3 beads, 1 ready"
                        , Query.findAll [ dataPart "id" ] >> Query.count (Expect.equal 3)
                        ]
        , test "two projects of one name fold apart" <|
            \_ ->
                listingProjects [ alphaProject, { alphaProject | project = "/x/alpha" } ]
                    |> update toggleAlpha
                    |> viewing
                    |> Expect.all
                        [ inSection 0 >> Query.find [ dataPart "header" ] >> Query.has [ ariaExpanded "false" ]
                        , inSection 1 >> Query.find [ dataPart "header" ] >> Query.has [ ariaExpanded "true" ]
                        ]
        , test "a fold outlasts a read of the backlog and a visit to another tab" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> update (backlogOf [ alphaProject, betaProject ])
                    |> update (Page.TabOpened "board")
                    |> update (Page.TabOpened "backlog")
                    |> viewing
                    |> inSection 0
                    |> Query.find [ dataPart "header" ]
                    |> Query.has [ ariaExpanded "false" ]
        , test "j skips a folded project" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> pressJ
                    |> viewing
                    |> Query.find [ dataPlace "focused" ]
                    |> Query.find [ dataPart "id" ]
                    |> Query.has [ exactText "be-1" ]
        , describe "a fold takes the focus and the open choices from its own project's beads alone"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            foldable
                                |> update row.before
                                |> update toggleAlpha
                                |> update toggleAlpha
                                |> viewing
                                |> Query.findAll [ row.shown ]
                                |> Query.count (Expect.equal row.want)
                )
                [ { name = "the focused bead of the folded project is no longer focused", before = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-1" }), shown = dataPlace "focused", want = 0 }
                , { name = "a focused bead of another project keeps the focus", before = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/beta", id = "be-1" }), shown = dataPlace "focused", want = 1 }
                , { name = "the open choices of a bead of the folded project are closed", before = Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-1" }), shown = dataPart "choices", want = 0 }
                , { name = "the open choices of a bead of another project stay open", before = Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/beta", id = "be-1" }), shown = dataPart "choices", want = 1 }
                ]
            )
        , test "a fold sends nothing and changes no priority, with a bead's choices open" <|
            \_ ->
                let
                    choosing : Page.Model
                    choosing =
                        update (Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-1" })) foldable
                in
                choosing
                    |> Expect.all
                        [ requested toggleAlpha >> Expect.equal []
                        , update toggleAlpha
                            >> update toggleAlpha
                            >> viewing
                            >> Query.find [ dataPart "bead", containing [ exactText "al-1" ] ]
                            >> Expect.all
                                [ Query.find [ dataPart "priority" ] >> Query.has [ exactText "P1" ]
                                , Query.hasNot [ dataPart "unsent" ]
                                ]
                        ]
        , test "ticks outlast a fold and a read of the backlog made while folded" <|
            \_ ->
                let
                    folded : Page.Model
                    folded =
                        foldable
                            |> update (Page.BacklogSectionMsg (BacklogSection.BeadTicked { project = "/w/alpha", id = "al-1" }))
                            |> update (Page.BacklogSectionMsg (BacklogSection.BeadTicked { project = "/w/alpha", id = "al-2" }))
                            |> update toggleAlpha
                            |> update (backlogOf [ alphaProject, betaProject ])
                in
                folded
                    |> Expect.all
                        [ viewing >> Query.find [ id "start-selected" ] >> Query.has [ exactText "Start work on selected (2)" ]
                        , update toggleAlpha
                            >> viewing
                            >> Query.findAll [ tag "input", attribute (Html.Attributes.checked True) ]
                            >> Query.count (Expect.equal 2)
                        ]
        , test "the folds are not shared with the Work tab's" <|
            \_ ->
                let
                    foldedOnWork : Page.Model
                    foldedOnWork =
                        update (Page.WorkSectionMsg (WorkSection.ProjectToggled "alpha")) foldable
                in
                Expect.all
                    [ \_ -> foldedKey "foldedProjects" (update toggleAlpha foldable) |> Expect.equal (Ok Nothing)
                    , \_ -> foldedKey "foldedBacklogProjects" foldedOnWork |> Expect.equal (Ok Nothing)
                    , \_ -> viewing foldedOnWork |> inSection 0 |> Query.find [ dataPart "header" ] |> Query.has [ ariaExpanded "true" ]
                    ]
                    ()
        , test "the saved page lists the folded projects' folders only while something is folded" <|
            \_ ->
                foldable
                    |> Expect.all
                        [ foldedKey "foldedBacklogProjects" >> Expect.equal (Ok Nothing)
                        , update toggleAlpha >> foldedKey "foldedBacklogProjects" >> Expect.equal (Ok (Just [ "/w/alpha" ]))
                        , update toggleAlpha >> update toggleAlpha >> foldedKey "foldedBacklogProjects" >> Expect.equal (Ok Nothing)
                        ]
        , test "a restored report shows the folds its saved page held" <|
            \_ ->
                restoring
                    |> update (reportArrives (update toggleAlpha foldable))
                    |> viewing
                    |> inSection 0
                    |> Query.find [ dataPart "header" ]
                    |> Query.has [ ariaExpanded "false" ]
        , test "a saved page without the folds opens with every project unfolded" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> Page.encodeModel
                    |> without [ "foldedBacklogProjects" ]
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map (viewing >> Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 3))
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        ]


foldable : Page.Model
foldable =
    listingProjects [ alphaProject, betaProject ]


foldedKey : String -> Page.Model -> Result Decode.Error (Maybe (List String))
foldedKey field =
    Page.encodeModel >> Decode.decodeValue (Decode.maybe (Decode.field field (Decode.list Decode.string)))
