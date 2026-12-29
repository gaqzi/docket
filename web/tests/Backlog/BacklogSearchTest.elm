module Backlog.BacklogSearchTest exposing (suite)

import Backlog.BacklogFixtures exposing (Line(..), Section(..), alphaProject, backlogOf, betaProject, drawnAs, epic, icon, inSection, install, item, labelled, listingProjects, loaded, nameLineReads, phoneApp, pressKey, ready, reportArrives, requested, restoring, toggleAlpha, under, without)
import Backlog.BacklogSection as BacklogSection
import Expect
import Html.Attributes
import Json.Decode as Decode
import Page.Modals as Modals
import Page.Page as Page
import Set
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, containing, exactText, id, tag, text)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataPlace)


suite : Test
suite =
    describe "BacklogSearch"
        [ searching
        , searchState
        , matching
        ]


matching : Test
matching =
    describe "which beads a search by label lists"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        Backlog.find row.words row.beads
                            |> (\found -> { listed = List.map .id found.beads, above = Set.toList found.above, matches = found.matches })
                            |> Expect.equal { listed = row.listed, above = row.above, matches = row.matches }
            )
            [ { name = "a word in a label lists that bead, and its epic as above it", words = "triage", beads = searchBeads, listed = [ "al-1", "al-2" ], above = [ "al-1" ], matches = 1 }
            , { name = "part of a label typed in capitals matches", words = "TRI", beads = searchBeads, listed = [ "al-1", "al-2" ], above = [ "al-1" ], matches = 1 }
            , { name = "a label in capitals is matched by small letters", words = "cart", beads = [ labelled [ "Area:Cart" ] (item "al-1" 1), item "al-2" 1 ], listed = [ "al-1" ], above = [], matches = 1 }
            , { name = "the matches and what is above them keep the order given", words = "area:mail", beads = searchBeads, listed = [ "al-1", "al-3", "al-4" ], above = [ "al-1" ], matches = 2 }
            , { name = "two words can match two labels of one bead", words = "area await", beads = searchBeads, listed = [ "al-4" ], above = [], matches = 1 }
            , { name = "words held by different beads alone match none", words = "mail triage", beads = searchBeads, listed = [], above = [], matches = 0 }
            , { name = "a match with matches under it is not one listed only for them, and a bead with no label is left out", words = "area", beads = searchBeads, listed = [ "al-1", "al-2", "al-3", "al-4" ], above = [], matches = 4 }
            , { name = "a bead under a match that does not match is left out", words = "area:cart", beads = searchBeads, listed = [ "al-1", "al-2" ], above = [], matches = 2 }
            , { name = "words are split at any white space, around them too", words = " \tarea\n  await ", beads = searchBeads, listed = [ "al-4" ], above = [], matches = 1 }
            , { name = "an empty field lists every bead", words = "", beads = searchBeads, listed = [ "al-1", "al-2", "al-3", "al-4", "al-5" ], above = [], matches = 5 }
            , { name = "a field of white space lists every bead", words = " \t ", beads = searchBeads, listed = [ "al-1", "al-2", "al-3", "al-4", "al-5" ], above = [], matches = 5 }
            , { name = "a word of a title finds nothing", words = "login", beads = searchBeads, listed = [], above = [], matches = 0 }
            , { name = "an id finds nothing", words = "al-2", beads = searchBeads, listed = [], above = [], matches = 0 }
            , { name = "every bead above a match is listed, through those listed after their children", words = "triage", beads = List.reverse deepBeads, listed = [ "al-e.1.1", "al-e.1", "al-e" ], above = [ "al-e", "al-e.1" ], matches = 1 }
            , { name = "a match whose parent is not listed has nothing above it", words = "triage", beads = [ labelled [ "triage" ] (item "al-1" 1) |> under "al-x", item "al-2" 1 ], listed = [ "al-1" ], above = [], matches = 1 }
            , { name = "in a ring of parents the other bead is above the match", words = "triage", beads = [ item "al-11" 1 |> under "al-12", labelled [ "triage" ] (item "al-12" 1) |> under "al-11" ], listed = [ "al-11", "al-12" ], above = [ "al-11" ], matches = 1 }
            ]
        )


searching : Test
searching =
    describe "the backlog while the field \"Find by label\" is used"
        [ test "the field is the first input of the tab, a text input, empty on a page just opened" <|
            \_ ->
                searchable
                    |> viewing
                    |> Query.findAll [ tag "input" ]
                    |> Query.index 0
                    |> Query.has [ findField, attribute (Html.Attributes.type_ "text"), attribute (Html.Attributes.value "") ]
        , test "typing in the field sends its whole text" <|
            \_ ->
                searchable
                    |> viewing
                    |> Query.find [ tag "input", findField ]
                    |> Event.simulate (Event.input " area mail")
                    |> Event.expect (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped " area mail"))
        , describe "the matches keep their places in the tree, and what stands above them is marked"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listingProjects row.projects
                                |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped row.words))
                                |> viewing
                                |> Expect.all
                                    [ idsRead row.ids
                                    , markedAbove row.above
                                    ]
                )
                [ { name = "a match's epic has its heading marked", projects = searchProjects, words = "triage", ids = [ "al-1", "al-2" ], above = [ ( "heading", "al-1" ) ] }
                , { name = "beads with no epic stay ahead of the epic's", projects = searchProjects, words = "area:mail", ids = [ "al-4", "al-1", "al-3" ], above = [ ( "heading", "al-1" ) ] }
                , { name = "matches of every project are listed, none marked", projects = searchProjects, words = "area", ids = [ "al-4", "al-1", "al-2", "al-3", "be-1" ], above = [] }
                , { name = "a task above a match has its row marked", projects = [ { alphaProject | beads = deepBeads } ], words = "triage", ids = [ "al-e", "al-e.1", "al-e.1.1" ], above = [ ( "heading", "al-e" ), ( "bead", "al-e.1" ) ] }
                ]
            )
        , test "a match is as far in as before, with no \"No epic\" group when no bead without an epic is listed" <|
            \_ ->
                listingProjects [ { alphaProject | beads = deepBeads ++ [ item "al-9" 1 ] } ]
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> drawnAs [ Headed "al-e" [ Bead "al-e.1" [ Bead "al-e.1.1" [] ] ] ]
        , describe "\"Awaiting use\" lists and counts only the matches"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            List.foldl
                                (BacklogSection.BacklogLabelsTyped >> Page.BacklogSectionMsg >> update)
                                (listingProjects [ { alphaProject | beads = row.beads } ])
                                row.typed
                                |> viewing
                                |> drawnAs row.want
                )
                [ { name = "one that does not match is left out, and the epic of the match is not shown"
                  , beads = waitingBeads
                  , typed = [ "cart" ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-e.1" ] ]
                  }
                , { name = "with no match in it the group is not shown"
                  , beads = waitingBeads
                  , typed = [ "web" ]
                  , want = [ Headed "al-f" [ Bead "al-f.1" [] ] ]
                  }
                , { name = "an emptied field brings back the full list and its number"
                  , beads = waitingBeads
                  , typed = [ "cart", "" ]
                  , want = [ AwaitingUse "Awaiting use (2)" [ "al-e.1", "al-9" ], HeadedReading "al-e" "1 awaiting use", Headed "al-f" [ Bead "al-f.1" [] ] ]
                  }
                , { name = "a task whose only match awaits use is not shown either"
                  , beads = [ item "al-7" 1, labelled [ "cart", "awaiting-use" ] (item "al-8" 1) |> under "al-7" ]
                  , typed = [ "cart" ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-8" ] ]
                  }
                , { name = "one that does not match is not listed for a match under it, which keeps its epic"
                  , beads = [ phoneApp, labelled [ "awaiting-use" ] install, labelled [ "cart" ] icon ]
                  , typed = [ "cart" ]
                  , want = [ Headed "al-e" [ Bead "al-e.1.1" [] ] ]
                  }
                , { name = "an epic that matches counts the matches that await use, one under one that does not match too"
                  , beads = [ labelled [ "cart" ] phoneApp, labelled [ "awaiting-use" ] install, labelled [ "cart", "awaiting-use" ] icon ]
                  , typed = [ "cart" ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-e.1.1" ], HeadedReading "al-e" "1 awaiting use" ]
                  }
                ]
            )
        , describe "an epic that matches with no match under it does not say it has no beads"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listingProjects [ { alphaProject | beads = row.beads } ]
                                |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "cart"))
                                |> viewing
                                |> Expect.all
                                    [ idsRead [ "al-e" ]
                                    , Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                                    ]
                )
                [ { name = "an epic with no beads", beads = [ labelled [ "area:cart" ] phoneApp ] }
                , { name = "an epic whose beads do not match", beads = [ labelled [ "area:cart" ] phoneApp, install ] }
                ]
            )
        , describe "which projects are drawn, and what their name lines count"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listingProjects row.projects
                                |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped row.words))
                                |> viewing
                                |> projectsRead row.want
                )
                [ { name = "a project with no match is not shown, and the beads above are not counted", projects = searchProjects, words = "triage", want = [ ( "alpha", "1 of 5 beads" ) ] }
                , { name = "each project with a match counts its own, a project of one bead in the singular", projects = searchProjects, words = "area", want = [ ( "alpha", "4 of 5 beads" ), ( "beta", "1 of 1 bead" ) ] }
                , { name = "the count says nothing of ready beads", projects = [ { alphaProject | beads = [ ready (labelled [ "triage" ] (item "al-1" 1)), item "al-2" 1 ] } ], words = "triage", want = [ ( "alpha", "1 of 2 beads" ) ] }
                , { name = "a project with no beads is not shown", projects = [ { alphaProject | beads = [] }, searchBeta ], words = "web", want = [ ( "beta", "1 of 1 bead" ) ] }
                , { name = "a field of white space leaves the counts as they were", projects = searchProjects, words = "  ", want = [ ( "alpha", "5 beads" ), ( "beta", "1 bead" ) ] }
                , { name = "a project that could not be read stays beside a match", projects = [ unlistedAlpha, searchBeta ], words = "web", want = [ ( "alpha", "beads not listed" ), ( "beta", "1 of 1 bead" ) ] }
                ]
            )
        , test "when nothing matches the tab says so with the words trimmed, beside a project that could not be read" <|
            \_ ->
                listingProjects [ unlistedAlpha, searchBeta ]
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "  nosuch "))
                    |> viewing
                    |> Expect.all
                        [ Query.has [ containing [ exactText "No bead has labels matching “nosuch”" ] ]
                        , projectsRead [ ( "alpha", "beads not listed" ) ]
                        , Query.find [ dataPart "failure" ] >> Query.has [ exactText "bd could not list the beads: Error: database is locked" ]
                        , Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "  nosuch ") ]
                        ]
        , test "when nothing matches in readable projects the tab says so, the field as typed and no project drawn" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "nosuch"))
                    |> viewing
                    |> Expect.all
                        [ Query.has [ containing [ exactText "No bead has labels matching “nosuch”" ] ]
                        , Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "nosuch") ]
                        , projectsRead []
                        ]
        , test "a search with a match does not say that nothing matches" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> Query.hasNot [ text "No bead has labels matching" ]
        , test "an emptied field lists everything again, unmarked" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped ""))
                    |> viewing
                    |> Expect.all
                        [ idsRead [ "al-4", "al-1", "al-2", "al-3", "al-5", "be-1" ]
                        , markedAbove []
                        , projectsRead [ ( "alpha", "5 beads" ), ( "beta", "1 bead" ) ]
                        ]
        , test "a folded project stays folded, its name line counting the matches" <|
            \_ ->
                searchable
                    |> update toggleAlpha
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> inSection 0
                    |> Expect.all
                        [ nameLineReads "▸" "false" "alpha" "1 of 5 beads"
                        , Query.children [] >> Query.count (Expect.equal 1)
                        ]
        , test "a tick on a bead the search hides is still counted, and is there once the field is emptied" <|
            \_ ->
                let
                    searched : Page.Model
                    searched =
                        searchable
                            |> update (Page.BacklogSectionMsg (BacklogSection.BeadTicked { project = "/w/alpha", id = "al-3" }))
                            |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                            |> update (backlogOf searchProjects)
                in
                searched
                    |> Expect.all
                        [ viewing >> Query.find [ id "start-selected" ] >> Query.has [ exactText "Start work on selected (1)" ]
                        , update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped ""))
                            >> viewing
                            >> Query.find [ dataPart "bead", containing [ exactText "al-3" ] ]
                            >> Query.has [ tag "input", attribute (Html.Attributes.checked True) ]
                        ]
        , test "a bead shown for a match under it can be ticked" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> update (Page.BacklogSectionMsg (BacklogSection.BeadTicked { project = "/w/alpha", id = "al-1" }))
                    |> viewing
                    |> Query.find [ id "start-selected" ]
                    |> Query.has [ exactText "Start work on selected (1)" ]
        , test "the checkbox of a bead shown for a match under it is enabled" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> Query.find [ dataPart "heading", containing [ exactText "al-1" ] ]
                    |> Query.find [ tag "input" ]
                    |> Query.has [ attribute (Html.Attributes.disabled False) ]
        , describe "a press on the heading of a bead shown for a match under it opens, ticks or focuses it"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            searchable
                                |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                                |> viewing
                                |> Query.find [ dataPart "heading", containing [ exactText "al-1" ] ]
                                |> row.pressed
                                |> Event.simulate Event.click
                                |> Event.expect row.want
                )
                [ { name = "its id link opens the bead with its project", pressed = Query.find [ tag "a", dataPart "bead-link" ], want = Page.ModalsMsg (Modals.BeadOpened "al-1" "/w/alpha") }
                , { name = "its checkbox ticks the bead", pressed = Query.find [ tag "input" ], want = Page.BacklogSectionMsg (BacklogSection.BeadTicked { project = "/w/alpha", id = "al-1" }) }
                , { name = "the line itself focuses the bead", pressed = identity, want = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-1" }) }
                ]
            )
        , describe "j and k move over the listed beads only"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            List.foldl pressKey (update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped row.words)) searchable) row.keys
                                |> viewing
                                |> Query.find [ dataPlace "focused" ]
                                |> Query.find [ dataPart "id" ]
                                |> Query.has [ exactText row.focused ]
                )
                [ { name = "j stops at the last match, short of a project left out", words = "triage", keys = [ "j", "j", "j", "j" ], focused = "al-2" }
                , { name = "j passes over a hidden bead", words = "area:mail", keys = [ "j", "j", "j" ], focused = "al-3" }
                , { name = "k goes back to the bead above the match", words = "area:mail", keys = [ "j", "j", "j", "k" ], focused = "al-1" }
                ]
            )
        , describe "a search takes the focus and the open choices from the beads it hides alone"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            searchable
                                |> update row.before
                                |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                                |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped ""))
                                |> viewing
                                |> Query.findAll [ row.shown ]
                                |> Query.count (Expect.equal row.want)
                )
                [ { name = "a hidden bead loses the focus", before = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-3" }), shown = dataPlace "focused", want = 0 }
                , { name = "a match keeps the focus", before = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-2" }), shown = dataPlace "focused", want = 1 }
                , { name = "a bead above a match keeps the focus", before = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-1" }), shown = dataPlace "focused", want = 1 }
                , { name = "the choices of a hidden bead close", before = Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-3" }), shown = dataPart "choices", want = 0 }
                , { name = "the choices of a match stay open", before = Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-2" }), shown = dataPart "choices", want = 1 }
                ]
            )
        , test "typing sends nothing, with the choices open on a bead it hides" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-3" }))
                    |> requested (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> Expect.equal []
        , describe "a read that changes labels during a search takes the focus and the choices from a bead it no longer lists"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            searchable
                                |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                                |> update row.before
                                |> update (backlogOf [ { searchAlpha | beads = relabelledBeads }, searchBeta ])
                                |> update (backlogOf searchProjects)
                                |> viewing
                                |> Query.findAll [ row.shown ]
                                |> Query.count (Expect.equal row.want)
                )
                [ { name = "the focused bead that stopped matching loses the focus", before = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-2" }), shown = dataPlace "focused", want = 0 }
                , { name = "the open choices of a bead that stopped matching close", before = Page.BacklogSectionMsg (BacklogSection.ChoicesOpened { project = "/w/alpha", id = "al-2" }), shown = dataPart "choices", want = 0 }
                , { name = "a bead still listed keeps the focus", before = Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-1" }), shown = dataPlace "focused", want = 1 }
                ]
            )
        , test "with the field empty, a focused bead that a read no longer lists stays unfocused when it is listed again" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BeadFocused { project = "/w/alpha", id = "al-3" }))
                    |> update (backlogOf [ { searchAlpha | beads = List.filter (\bead -> bead.id /= "al-3") searchBeads }, searchBeta ])
                    |> update (backlogOf searchProjects)
                    |> viewing
                    |> Query.findAll [ dataPlace "focused" ]
                    |> Query.count (Expect.equal 0)
        ]


searchState : Test
searchState =
    describe "the words of a search"
        [ test "they stay and hold over a read of the backlog and a visit to another tab" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> update (backlogOf [ { searchAlpha | beads = relabelledBeads }, searchBeta ])
                    |> update (Page.TabOpened "board")
                    |> update (Page.TabOpened "backlog")
                    |> viewing
                    |> Expect.all
                        [ Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "triage") ]
                        , idsRead [ "al-1", "al-3" ]
                        ]
        , test "the Backlog tab's count does not change with them" <|
            \_ ->
                listingProjects [ alphaProject ]
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "nosuch"))
                    |> viewing
                    |> Query.find [ dataPiece "tabs" ]
                    |> Query.has [ containing [ exactText "Backlog (1 ready)" ] ]
        , test "a report's history records them" <|
            \_ ->
                loaded
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "ui"))
                    |> Page.messages
                    |> Expect.equal [ "BacklogLoaded", "BacklogLabelsTyped" ]
        , test "the saved page holds the field's text only while there is some" <|
            \_ ->
                searchable
                    |> Expect.all
                        [ savedPageLabels >> Expect.equal (Ok Nothing)
                        , update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped " Triage ")) >> savedPageLabels >> Expect.equal (Ok (Just " Triage "))
                        , update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage")) >> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "")) >> savedPageLabels >> Expect.equal (Ok Nothing)
                        ]
        , test "a restored report shows the search its saved page held" <|
            \_ ->
                restoring
                    |> update (reportArrives (update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage")) searchable))
                    |> viewing
                    |> Expect.all
                        [ Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "triage") ]
                        , idsRead [ "al-1", "al-2" ]
                        ]
        , test "a saved page without them opens with the field empty" <|
            \_ ->
                searchable
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "triage"))
                    |> Page.encodeModel
                    |> without [ "backlogLabels" ]
                    |> Decode.decodeValue Page.modelDecoder
                    |> Result.map
                        (viewing
                            >> Expect.all
                                [ Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "") ]
                                , idsRead [ "al-4", "al-1", "al-2", "al-3", "al-5", "be-1" ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the saved page did not decode")
        ]


{-| The beads of the search story's project alpha, in the order it lists them.
-}
searchBeads : List Backlog.Item
searchBeads =
    [ labelled [ "area:cart" ] (epic "al-1" "Cart" 1)
    , labelled [ "area:cart", "triage" ] (item "al-2" 1) |> under "al-1"
    , labelled [ "area:mail" ] (item "al-3" 1) |> under "al-1"
    , labelled [ "area:mail", "awaiting-use" ] (item "al-4" 1)
    , epic "al-5" "Sync" 1
    ]


{-| Two beads that await use, one of them its epic's only bead, and an epic with a
bead that does not.
-}
waitingBeads : List Backlog.Item
waitingBeads =
    [ phoneApp
    , labelled [ "area:cart", "awaiting-use" ] install
    , labelled [ "area:mail", "awaiting-use" ] (item "al-9" 2)
    , epic "al-f" "Sync" 2
    , labelled [ "area:web" ] (item "al-f.1" 2) |> under "al-f"
    ]


{-| The same beads after "triage" moved from al-2 to al-3.
-}
relabelledBeads : List Backlog.Item
relabelledBeads =
    List.map
        (\bead ->
            case bead.id of
                "al-2" ->
                    { bead | labels = [ "area:cart" ] }

                "al-3" ->
                    { bead | labels = [ "area:mail", "triage" ] }

                _ ->
                    bead
        )
        searchBeads


{-| An epic, its task and that task's task, which alone has a label.
-}
deepBeads : List Backlog.Item
deepBeads =
    [ phoneApp, install, labelled [ "triage" ] icon ]


searchAlpha : Backlog.Project
searchAlpha =
    { alphaProject | beads = searchBeads }


searchBeta : Backlog.Project
searchBeta =
    { betaProject | beads = [ labelled [ "area:web" ] (item "be-1" 1) ] }


unlistedAlpha : Backlog.Project
unlistedAlpha =
    { alphaProject | beads = [], error = Just "bd could not list the beads: Error: database is locked" }


searchProjects : List Backlog.Project
searchProjects =
    [ searchAlpha, searchBeta ]


searchable : Page.Model
searchable =
    listingProjects searchProjects


findField : Selector
findField =
    attribute (Html.Attributes.attribute "aria-label" "Find by label")


{-| The page lists these beads and epics, top to bottom, and no other.
-}
idsRead : List String -> Query.Single msg -> Expect.Expectation
idsRead ids page =
    let
        drawn : Query.Multiple msg
        drawn =
            Query.findAll [ dataPart "id" ] page
    in
    Expect.all
        ((\_ -> drawn |> Query.count (Expect.equal (List.length ids)))
            :: List.indexedMap (\index beadId _ -> drawn |> Query.index index |> Query.has [ exactText beadId ]) ids
        )
        ()


{-| These lines, each a data-part and a bead's id, are marked as listed only for
a match under them, and no other.
-}
markedAbove : List ( String, String ) -> Query.Single msg -> Expect.Expectation
markedAbove lines page =
    let
        marked : Query.Multiple msg
        marked =
            Query.findAll [ attribute (Html.Attributes.attribute "data-match" "above") ] page
    in
    Expect.all
        ((\_ -> marked |> Query.count (Expect.equal (List.length lines)))
            :: List.indexedMap
                (\index ( line, beadId ) _ ->
                    marked
                        |> Query.index index
                        |> Expect.all
                            [ Query.has [ dataPart line ]
                            , Query.find [ dataPart "id" ] >> Query.has [ exactText beadId ]
                            ]
                )
                lines
        )
        ()


{-| The page draws these projects, each with its name and count, and no other.
-}
projectsRead : List ( String, String ) -> Query.Single msg -> Expect.Expectation
projectsRead projects page =
    let
        drawn : Query.Multiple msg
        drawn =
            Query.findAll [ dataPiece "backlog-project" ] page
    in
    Expect.all
        ((\_ -> drawn |> Query.count (Expect.equal (List.length projects)))
            :: List.indexedMap
                (\index ( name, count ) _ ->
                    drawn
                        |> Query.index index
                        |> Expect.all
                            [ Query.find [ dataPart "name" ] >> Query.has [ exactText name ]
                            , Query.find [ dataPart "count" ] >> Query.has [ exactText count ]
                            ]
                )
                projects
        )
        ()


savedPageLabels : Page.Model -> Result Decode.Error (Maybe String)
savedPageLabels =
    Page.encodeModel >> Decode.decodeValue (Decode.maybe (Decode.field "backlogLabels" Decode.string))
