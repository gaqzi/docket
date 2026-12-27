module BacklogTest exposing (suite)

import Backlog
import BacklogTab
import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Set
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, containing, exactText, id, tag, text)


suite : Test
suite =
    describe "the backlog page"
        [ reading
        , drawing
        , grouping
        , tree
        , typeMarks
        , labelTags
        , folding
        , failures
        , recording
        , beside
        , snapshots
        , matching
        , searching
        , searchState
        , sessionNames
        , sessionPresses
        ]


sessionNames : Test
sessionNames =
    describe "the session named on a line in progress"
        [ describe "which lines name it, and where on the line"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listing [ row.bead ]
                                |> update (boardRead 1 [ cartDispatch ] row.units)
                                |> viewing
                                |> Query.find [ part row.line ]
                                |> followsTitle row.want
                )
                [ { name = "a bead's row, between its status and its priority", bead = inProgress (item "al-1" 1), units = [ cartUnit "al-1" ], line = "bead", want = [ Progress, SessionButton "Cart dispatch", Priority ] }
                , { name = "an epic's heading, before its priority", bead = inProgress phoneApp, units = [ cartUnit phoneApp.id ], line = "heading", want = [ SessionButton "Cart dispatch", Priority ] }
                , { name = "a ready epic's heading, after \"ready\" and its tags", bead = ready (labelled [ "awaiting-use" ] (inProgress phoneApp)), units = [ cartUnit phoneApp.id ], line = "heading", want = [ Ready, Tag "awaiting-use", SessionButton "Cart dispatch", Priority ] }
                , { name = "a bead's row with no session has nothing about one", bead = inProgress (item "al-1" 1), units = [], line = "bead", want = [ Progress, Priority ] }
                , { name = "an epic's heading with no session has nothing about one", bead = inProgress phoneApp, units = [], line = "heading", want = [ Priority ] }
                , { name = "an open bead names none, though a session records it", bead = item "al-1" 1, units = [ cartUnit "al-1" ], line = "bead", want = [ Status, Priority ] }
                , { name = "an open epic names none, though a session records it", bead = phoneApp, units = [ cartUnit phoneApp.id ], line = "heading", want = [ Priority ] }
                ]
            )
        , test "the name appears, changes and goes as later boards say" <|
            \_ ->
                let
                    reads : Int -> List Board.Running -> Main.Model -> Main.Model
                    reads seq running =
                        update (boardRead seq running [ cartUnit "al-1" ])

                    line : List Follower -> Main.Model -> Expect.Expectation
                    line want =
                        viewing >> Query.find [ part "bead" ] >> followsTitle want
                in
                listing [ inProgress (item "al-1" 1) ]
                    |> reads 1 []
                    |> Expect.all
                        [ line [ Progress, Priority ]
                        , reads 2 [ cartDispatch ] >> line [ Progress, SessionButton "Cart dispatch", Priority ]
                        , reads 2 [ cartDispatch ] >> reads 3 [ { cartDispatch | name = "Mail dispatch" } ] >> line [ Progress, SessionButton "Mail dispatch", Priority ]
                        , reads 2 [ cartDispatch ] >> reads 3 [] >> line [ Progress, Priority ]
                        ]
        ]


sessionPresses : Test
sessionPresses =
    describe "a press on a line's session"
        [ test "sends the project's name and the running session's id, and does not reach the row" <|
            \_ ->
                listing [ inProgress (item "al-1" 1) ]
                    |> update (boardRead 1 [ { cartDispatch | formerly = [ "S0" ] } ] [ Fixtures.unitIn "alpha" "S0" "al-1" ])
                    |> viewing
                    |> Query.find [ tag "button", part "session" ]
                    |> Event.simulate Event.click
                    |> Expect.all
                        [ Event.expect (Main.WorkSessionPressed "alpha" "S1")
                        , Event.expectStopPropagation
                        ]
        , describe "shows the Work tab with the project unfolded, opens no bead and keeps the ticks"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            List.foldl (Main.ProjectToggled >> update) (listing [ inProgress (item "al-1" 1) ]) row.folded
                                |> update (Main.BacklogTabMsg (BacklogTab.BeadTicked { project = "/w/alpha", id = "al-1" }))
                                |> update (Main.WorkSessionPressed "alpha" "S1")
                                |> (\m -> { screen = m.screen, folded = Set.toList m.foldedProjects, beadOpened = m.bead /= Nothing, ticked = m.backlogTab.ticked })
                                |> Expect.equal { screen = "work", folded = row.stillFolded, beadOpened = False, ticked = [ { project = "/w/alpha", id = "al-1" } ] }
                )
                [ { name = "a folded project is unfolded and another stays folded, though the session has no line there", folded = [ "alpha", "beta" ], stillFolded = [ "beta" ] }
                , { name = "an unfolded project stays unfolded", folded = [ "beta" ], stillFolded = [ "beta" ] }
                ]
            )
        ]


boardRead : Int -> List Board.Running -> List Board.Unit -> Main.Msg
boardRead seq running units =
    Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = seq, home = "", running = running, prefixes = [], units = units, sessions = [] })


cartDispatch : Board.Running
cartDispatch =
    let
        base : Board.Running
        base =
            Fixtures.running "S1"
    in
    { base | name = "Cart dispatch" }


cartUnit : String -> Board.Unit
cartUnit =
    Fixtures.unitIn "alpha" "S1"


inProgress : Backlog.Item -> Backlog.Item
inProgress bead =
    { bead | status = "in_progress" }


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
                    |> Event.expect (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped " area mail"))
        , describe "the matches keep their places in the tree, and what stands above them is marked"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listingProjects row.projects
                                |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped row.words))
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
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> drawnAs [ Headed "al-e" [ Bead "al-e.1" [ Bead "al-e.1.1" [] ] ] ]
        , describe "an epic that matches with no match under it does not say it has no beads"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listingProjects [ { alphaProject | beads = row.beads } ]
                                |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "cart"))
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
                                |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped row.words))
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
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "  nosuch "))
                    |> viewing
                    |> Expect.all
                        [ Query.has [ containing [ exactText "No bead has labels matching “nosuch”" ] ]
                        , projectsRead [ ( "alpha", "beads not listed" ) ]
                        , Query.find [ part "failure" ] >> Query.has [ exactText "bd could not list the beads: Error: database is locked" ]
                        , Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "  nosuch ") ]
                        ]
        , test "when nothing matches in readable projects the tab says so, the field as typed and no project drawn" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "nosuch"))
                    |> viewing
                    |> Expect.all
                        [ Query.has [ containing [ exactText "No bead has labels matching “nosuch”" ] ]
                        , Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "nosuch") ]
                        , projectsRead []
                        ]
        , test "a search with a match does not say that nothing matches" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> Query.hasNot [ text "No bead has labels matching" ]
        , test "an emptied field lists everything again, unmarked" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped ""))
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
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> inSection 0
                    |> Expect.all
                        [ nameLineReads "▸" "false" "alpha" "1 of 5 beads"
                        , Query.children [] >> Query.count (Expect.equal 1)
                        ]
        , test "a tick on a bead the search hides is still counted, and is there once the field is emptied" <|
            \_ ->
                let
                    searched : Main.Model
                    searched =
                        searchable
                            |> update (Main.BacklogTabMsg (BacklogTab.BeadTicked { project = "/w/alpha", id = "al-3" }))
                            |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                            |> update (backlogOf searchProjects)
                in
                searched
                    |> Expect.all
                        [ viewing >> Query.find [ id "start-selected" ] >> Query.has [ exactText "Start work on selected (1)" ]
                        , update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped ""))
                            >> viewing
                            >> Query.find [ part "bead", containing [ exactText "al-3" ] ]
                            >> Query.has [ tag "input", attribute (Html.Attributes.checked True) ]
                        ]
        , test "a bead shown for a match under it can be ticked" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> update (Main.BacklogTabMsg (BacklogTab.BeadTicked { project = "/w/alpha", id = "al-1" }))
                    |> viewing
                    |> Query.find [ id "start-selected" ]
                    |> Query.has [ exactText "Start work on selected (1)" ]
        , test "the checkbox of a bead shown for a match under it is enabled" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> viewing
                    |> Query.find [ part "heading", containing [ exactText "al-1" ] ]
                    |> Query.find [ tag "input" ]
                    |> Query.has [ attribute (Html.Attributes.disabled False) ]
        , describe "a press on the heading of a bead shown for a match under it opens, ticks or focuses it"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            searchable
                                |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                                |> viewing
                                |> Query.find [ part "heading", containing [ exactText "al-1" ] ]
                                |> row.pressed
                                |> Event.simulate Event.click
                                |> Event.expect row.want
                )
                [ { name = "its id link opens the bead with its project", pressed = Query.find [ tag "a", part "bead-link" ], want = Main.BeadOpened "al-1" "/w/alpha" }
                , { name = "its checkbox ticks the bead", pressed = Query.find [ tag "input" ], want = Main.BacklogTabMsg (BacklogTab.BeadTicked { project = "/w/alpha", id = "al-1" }) }
                , { name = "the line itself focuses the bead", pressed = identity, want = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-1" }) }
                ]
            )
        , describe "j and k move over the listed beads only"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            List.foldl pressKey (update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped row.words)) searchable) row.keys
                                |> viewing
                                |> Query.find [ place "focused" ]
                                |> Query.find [ part "id" ]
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
                                |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                                |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped ""))
                                |> viewing
                                |> Query.findAll [ row.shown ]
                                |> Query.count (Expect.equal row.want)
                )
                [ { name = "a hidden bead loses the focus", before = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-3" }), shown = place "focused", want = 0 }
                , { name = "a match keeps the focus", before = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-2" }), shown = place "focused", want = 1 }
                , { name = "a bead above a match keeps the focus", before = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-1" }), shown = place "focused", want = 1 }
                , { name = "the choices of a hidden bead close", before = Main.BacklogTabMsg (BacklogTab.ChoicesOpened { project = "/w/alpha", id = "al-3" }), shown = part "choices", want = 0 }
                , { name = "the choices of a match stay open", before = Main.BacklogTabMsg (BacklogTab.ChoicesOpened { project = "/w/alpha", id = "al-2" }), shown = part "choices", want = 1 }
                ]
            )
        , test "typing sends nothing, with the choices open on a bead it hides" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.ChoicesOpened { project = "/w/alpha", id = "al-3" }))
                    |> requested (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> Expect.equal []
        , describe "a read that changes labels during a search takes the focus and the choices from a bead it no longer lists"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            searchable
                                |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                                |> update row.before
                                |> update (backlogOf [ { searchAlpha | beads = relabelledBeads }, searchBeta ])
                                |> update (backlogOf searchProjects)
                                |> viewing
                                |> Query.findAll [ row.shown ]
                                |> Query.count (Expect.equal row.want)
                )
                [ { name = "the focused bead that stopped matching loses the focus", before = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-2" }), shown = place "focused", want = 0 }
                , { name = "the open choices of a bead that stopped matching close", before = Main.BacklogTabMsg (BacklogTab.ChoicesOpened { project = "/w/alpha", id = "al-2" }), shown = part "choices", want = 0 }
                , { name = "a bead still listed keeps the focus", before = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-1" }), shown = place "focused", want = 1 }
                ]
            )
        , test "with the field empty, a focused bead that a read no longer lists stays unfocused when it is listed again" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-3" }))
                    |> update (backlogOf [ { searchAlpha | beads = List.filter (\bead -> bead.id /= "al-3") searchBeads }, searchBeta ])
                    |> update (backlogOf searchProjects)
                    |> viewing
                    |> Query.findAll [ place "focused" ]
                    |> Query.count (Expect.equal 0)
        ]


searchState : Test
searchState =
    describe "the words of a search"
        [ test "they stay and hold over a read of the backlog and a visit to another tab" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> update (backlogOf [ { searchAlpha | beads = relabelledBeads }, searchBeta ])
                    |> update (Main.TabOpened "board")
                    |> update (Main.TabOpened "backlog")
                    |> viewing
                    |> Expect.all
                        [ Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "triage") ]
                        , idsRead [ "al-1", "al-3" ]
                        ]
        , test "the Backlog tab's count does not change with them" <|
            \_ ->
                listingProjects [ alphaProject ]
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "nosuch"))
                    |> viewing
                    |> Query.find [ piece "tabs" ]
                    |> Query.has [ containing [ exactText "Backlog (1 ready)" ] ]
        , test "a report's history records them" <|
            \_ ->
                loaded
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "ui"))
                    |> Main.messages
                    |> Expect.equal [ "BacklogLoaded", "BacklogLabelsTyped" ]
        , test "the snapshot holds the field's text only while there is some" <|
            \_ ->
                searchable
                    |> Expect.all
                        [ snapshotLabels >> Expect.equal (Ok Nothing)
                        , update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped " Triage ")) >> snapshotLabels >> Expect.equal (Ok (Just " Triage "))
                        , update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage")) >> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "")) >> snapshotLabels >> Expect.equal (Ok Nothing)
                        ]
        , test "a restored report shows the search its snapshot held" <|
            \_ ->
                restoring
                    |> update (reportArrives (update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage")) searchable))
                    |> viewing
                    |> Expect.all
                        [ Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "triage") ]
                        , idsRead [ "al-1", "al-2" ]
                        ]
        , test "a snapshot saved without them opens with the field empty" <|
            \_ ->
                searchable
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLabelsTyped "triage"))
                    |> Main.encodeModel
                    |> without [ "backlogLabels" ]
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map
                        (viewing
                            >> Expect.all
                                [ Query.find [ tag "input", findField ] >> Query.has [ attribute (Html.Attributes.value "") ]
                                , idsRead [ "al-4", "al-1", "al-2", "al-3", "al-5", "be-1" ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the snapshot did not decode")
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


searchable : Main.Model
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
            Query.findAll [ part "id" ] page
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
                            [ Query.has [ part line ]
                            , Query.find [ part "id" ] >> Query.has [ exactText beadId ]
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
            Query.findAll [ piece "backlog-project" ] page
    in
    Expect.all
        ((\_ -> drawn |> Query.count (Expect.equal (List.length projects)))
            :: List.indexedMap
                (\index ( name, count ) _ ->
                    drawn
                        |> Query.index index
                        |> Expect.all
                            [ Query.find [ part "name" ] >> Query.has [ exactText name ]
                            , Query.find [ part "count" ] >> Query.has [ exactText count ]
                            ]
                )
                projects
        )
        ()


snapshotLabels : Main.Model -> Result Decode.Error (Maybe String)
snapshotLabels =
    Main.encodeModel >> Decode.decodeValue (Decode.maybe (Decode.field "backlogLabels" Decode.string))


reading : Test
reading =
    describe "reading the backlog"
        [ describe "when the page opens"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view row.unsent
                                |> requested Main.Started
                                |> Expect.equal row.want
                )
                [ { name = "the board page asks for the board and the backlog"
                  , view = "board"
                  , unsent = Nothing
                  , want = [ readBoard, readBacklog ]
                  }
                , { name = "the Work page asks for the board and the backlog"
                  , view = "work"
                  , unsent = Nothing
                  , want = [ readBoard, readBacklog ]
                  }
                , { name = "the backlog page asks for the board and the backlog"
                  , view = "backlog"
                  , unsent = Nothing
                  , want = [ readBoard, readBacklog ]
                  }
                , { name = "a page with a stored change sends it first, then reads the board and the backlog"
                  , view = "board"
                  , unsent = Just storedPick
                  , want = [ ( "POST", "/api/cards/c1/answer" ), readBoard, readBacklog ]
                  }
                ]
            )
        , test "the backlog is read every 15 s" <|
            \_ -> Main.backlogInterval |> Expect.within (Expect.Absolute 0) 15000
        , test "by the clock, every tab reads the board and, at its own interval, the backlog" <|
            \_ ->
                Main.ticks
                    |> Expect.equal
                        [ ( Main.pollInterval, Main.Tick )
                        , ( Main.backlogInterval, Main.BacklogTabMsg BacklogTab.BacklogTick )
                        ]
        , describe "on a tick"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.view Nothing
                                |> requested row.msg
                                |> Expect.equal row.want
                )
                [ { name = "the backlog page's board poll goes on"
                  , view = "backlog"
                  , msg = Main.Tick
                  , want = [ readBoard ]
                  }
                , { name = "the board page reads the backlog on the backlog's tick"
                  , view = "board"
                  , msg = Main.BacklogTabMsg BacklogTab.BacklogTick
                  , want = [ readBacklog ]
                  }
                , { name = "the Work page reads the backlog on the backlog's tick"
                  , view = "work"
                  , msg = Main.BacklogTabMsg BacklogTab.BacklogTick
                  , want = [ readBacklog ]
                  }
                , { name = "the backlog page reads the backlog on the backlog's tick"
                  , view = "backlog"
                  , msg = Main.BacklogTabMsg BacklogTab.BacklogTick
                  , want = [ readBacklog ]
                  }
                ]
            )
        , test "a page loading a report reads nothing on the backlog's tick" <|
            \_ ->
                restoring
                    |> requested (Main.BacklogTabMsg BacklogTab.BacklogTick)
                    |> Expect.equal []
        ]


drawing : Test
drawing =
    describe "a loaded backlog"
        [ test "each project has a section headed by its name, in the order given" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ tag "section", piece "backlog-project" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.find [ part "name" ] >> Query.has [ exactText "alpha" ]
                        , Query.index 1 >> Query.find [ part "name" ] >> Query.has [ exactText "beta" ]
                        ]
        , test "a bead's row shows its id, title, status and priority, and the rows keep the server's order" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ part "bead" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> rowReads "al-2" "Pick a font" "in_progress" "P2"
                        , Query.index 1 >> rowReads "al-1" "Fix the login" "open" "P1"
                        ]
        , test "a project with no beads says so" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ piece "backlog-project" ]
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ containing [ exactText "No unclosed beads" ] ]
                        , Query.index 0 >> Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                        ]
        , test "pressing a bead's id opens the bead with its project" <|
            \_ ->
                viewing loaded
                    |> Query.find [ tag "a", part "bead-link", containing [ exactText "al-1" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "al-1" "/w/alpha")
        , test "a failed read keeps the backlog last shown" <|
            \_ ->
                loaded
                    |> update (Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Err "Cannot reach the server")))
                    |> viewing
                    |> Query.findAll [ part "bead" ]
                    |> Query.count (Expect.equal 2)
        , test "a later read holding a new bead draws it" <|
            \_ ->
                loaded
                    |> update grownRead
                    |> viewing
                    |> Query.findAll [ part "bead" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 3)
                        , Query.index 2 >> rowReads "al-3" "Ship it" "open" "P3"
                        ]
        , test "an opened bead is drawn in the bead panel over the backlog" <|
            \_ ->
                loaded
                    |> update (Main.BeadOpened "al-1" "/w/alpha")
                    |> viewing
                    |> Expect.all
                        [ Query.find [ piece "bead-panel" ] >> Query.find [ part "id" ] >> Query.has [ exactText "al-1" ]
                        , Query.findAll [ part "bead" ] >> Query.count (Expect.equal 2)
                        ]
        ]


grouping : Test
grouping =
    describe "the groups of a section"
        [ describe "which lines each group draws, and how far in"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listing row.beads
                                |> viewing
                                |> drawnAs row.want
                )
                [ { name = "beads with no epic come first, and each bead stands below its parent, through a feature listed after its child"
                  , beads = [ icon, crash, phoneApp, install ]
                  , want = [ NoEpic [ Bead "al-9" [] ], Headed "al-e" [ Bead "al-e.1" [ Bead "al-e.1.1" [] ] ] ]
                  }
                , { name = "a more urgent epic's group comes before a less urgent one's"
                  , beads = [ epic "al-a" "Answers" 0, icon, crash, phoneApp, install ]
                  , want = [ NoEpic [ Bead "al-9" [] ], Headed "al-a" [], Headed "al-e" [ Bead "al-e.1" [ Bead "al-e.1.1" [] ] ] ]
                  }
                , { name = "epic groups keep the server's order where the ids run the other way"
                  , beads = [ epic "al-z" "Sync" 0, phoneApp ]
                  , want = [ Headed "al-z" [], Headed "al-e" [] ]
                  }
                , { name = "a section with no bead outside an epic has no \"No epic\" group"
                  , beads = [ phoneApp, install ]
                  , want = [ Headed "al-e" [ Bead "al-e.1" [] ] ]
                  }
                , { name = "a nested epic stands below its parent epic, with its own beads below it"
                  , beads = [ phoneApp, offline, item "al-e.2.1" 3 |> under "al-e.2" ]
                  , want = [ Headed "al-e" [ Epic "al-e.2" [ Bead "al-e.2.1" [] ] ] ]
                  }
                , { name = "a nested epic with no listed bead says so one level below it"
                  , beads = [ phoneApp, offline ]
                  , want = [ Headed "al-e" [ Epic "al-e.2" [] ] ]
                  }
                , { name = "a bead and an epic whose parent is not listed count as without one"
                  , beads = [ phoneApp, item "al-5" 2 |> under "al-x", epic "al-f" "Sync" 2 |> under "al-x" ]
                  , want = [ NoEpic [ Bead "al-5" [] ], Headed "al-e" [], Headed "al-f" [] ]
                  }
                , { name = "a project with no beads has no group"
                  , beads = []
                  , want = []
                  }
                , { name = "a ready bead comes before a more urgent bead of its epic that is not"
                  , beads = [ phoneApp, item "al-e.2" 0 |> under "al-e", ready install ]
                  , want = [ Headed "al-e" [ Bead "al-e.1" [], Bead "al-e.2" [] ] ]
                  }
                , { name = "the ready beads and then the rest each keep the server's order"
                  , beads = [ item "al-4" 0, ready (item "al-3" 1), item "al-2" 2, ready (item "al-1" 3) ]
                  , want = [ NoEpic [ Bead "al-3" [], Bead "al-1" [], Bead "al-4" [], Bead "al-2" [] ] ]
                  }
                , { name = "a ready epic with a ready bead stays behind a more urgent epic"
                  , beads = [ epic "al-a" "Answers" 0, ready phoneApp, ready install ]
                  , want = [ Headed "al-a" [], Headed "al-e" [ Bead "al-e.1" [] ] ]
                  }
                , { name = "a ready bead comes first among the beads of a task"
                  , beads = [ item "al-7" 1, item "al-1" 1 |> under "al-7", ready (item "al-2" 1 |> under "al-7") ]
                  , want = [ NoEpic [ Bead "al-7" [ Bead "al-2" [], Bead "al-1" [] ] ] ]
                  }
                , { name = "a ready bead further down moves nothing above it"
                  , beads = [ item "al-7" 1, item "al-1" 1 |> under "al-7", item "al-2" 1 |> under "al-7", ready (item "al-3" 1 |> under "al-2") ]
                  , want = [ NoEpic [ Bead "al-7" [ Bead "al-1" [], Bead "al-2" [ Bead "al-3" [] ] ] ] ]
                  }
                , { name = "a ready nested epic comes before the other beads of its parent"
                  , beads = [ phoneApp, install, ready offline ]
                  , want = [ Headed "al-e" [ Epic "al-e.2" [], Bead "al-e.1" [] ] ]
                  }
                , { name = "beads that are each other's parents are each listed once, the one listed first on top"
                  , beads = background ++ [ item "al-11" 1 |> under "al-12", item "al-12" 1 |> under "al-11" ]
                  , want =
                        [ NoEpic [ Bead "al-9" [], Bead "al-7" [ Bead "al-8" [] ], Bead "al-11" [ Bead "al-12" [] ] ]
                        , backgroundEpic
                        , Headed "al-10" []
                        ]
                  }
                , { name = "in a ring of parents an epic listed first heads a group over the other"
                  , beads = [ phoneApp |> under "al-e.1", install ]
                  , want = [ Headed "al-e" [ Bead "al-e.1" [] ] ]
                  }
                , { name = "in a ring of parents an epic listed second stands below the first, with no bead of its own"
                  , beads = [ install, phoneApp |> under "al-e.1" ]
                  , want = [ NoEpic [ Bead "al-e.1" [ Epic "al-e" [] ] ] ]
                  }
                , { name = "a bead below a ring and listed ahead of it stands under its parent, not at the top"
                  , beads = [ item "al-3" 1 |> under "al-1", item "al-1" 1 |> under "al-2", item "al-2" 1 |> under "al-1" ]
                  , want = [ NoEpic [ Bead "al-1" [ Bead "al-3" [], Bead "al-2" [] ] ] ]
                  }
                , { name = "a bead that is its own parent is listed once"
                  , beads = [ item "al-1" 1 |> under "al-1" ]
                  , want = [ NoEpic [ Bead "al-1" [] ] ]
                  }
                , { name = "the whole tree: ready beads first among those of one parent, epics in the server's order"
                  , beads = background
                  , want =
                        [ NoEpic [ Bead "al-9" [], Bead "al-7" [ Bead "al-8" [] ] ]
                        , backgroundEpic
                        , Headed "al-10" []
                        ]
                  }
                ]
            )
        , describe "the \"ready\" mark"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listing row.beads
                                |> viewing
                                |> Expect.all
                                    [ Query.find [ part "heading" ] >> markedReady row.heading
                                    , Query.findAll [ part "bead" ] >> Query.index 0 >> markedReady row.first
                                    , Query.findAll [ part "bead" ] >> Query.index 1 >> markedReady row.second
                                    ]
                )
                [ { name = "is on a ready bead's row, and not on its epic or a bead that is not ready"
                  , beads = [ phoneApp, ready install, item "al-e.2" 3 |> under "al-e" ]
                  , heading = 0
                  , first = 1
                  , second = 0
                  }
                , { name = "is on a ready epic's heading, and not on its beads that are not ready"
                  , beads = [ ready phoneApp, install, item "al-e.2" 3 |> under "al-e" ]
                  , heading = 1
                  , first = 0
                  , second = 0
                  }
                ]
            )
        , test "an epic's heading shows its id, title and priority" <|
            \_ ->
                listing [ phoneApp ]
                    |> viewing
                    |> Query.find [ part "group" ]
                    |> Query.find [ part "heading" ]
                    |> Expect.all
                        [ Query.find [ part "id" ] >> Query.has [ exactText "al-e" ]
                        , Query.find [ part "title" ] >> Query.has [ exactText "Phone app" ]
                        , Query.find [ part "priority" ] >> Query.has [ exactText "P1" ]
                        ]
        , test "pressing the id in an epic's heading opens the epic with its project" <|
            \_ ->
                listing [ phoneApp ]
                    |> viewing
                    |> Query.find [ part "heading" ]
                    |> Query.find [ tag "a", part "bead-link", containing [ exactText "al-e" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.BeadOpened "al-e" "/w/alpha")
        , test "a nested epic's heading shows what any epic's does, and no status" <|
            \_ ->
                listing [ phoneApp, offline ]
                    |> viewing
                    |> Query.find [ part "heading", containing [ exactText "al-e.2" ] ]
                    |> Expect.all
                        [ Query.has [ tag "input", attribute (Html.Attributes.type_ "checkbox") ]
                        , Query.find [ part "type" ] >> isTypeMark "📦" "epic"
                        , Query.find [ part "title" ] >> Query.has [ exactText "Offline" ]
                        , Query.find [ part "priority" ] >> Query.has [ exactText "P2" ]
                        , Query.findAll [ part "status" ] >> Query.count (Expect.equal 0)
                        ]
        ]


tree : Test
tree =
    describe "the focus in the tree"
        [ test "a press on a child's row focuses that bead alone" <|
            \_ ->
                listing background
                    |> pressRow "al-2"
                    |> viewing
                    |> Query.findAll [ place "focused" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.find [ part "id" ] >> Query.has [ exactText "al-2" ]
                        ]
        , test "j goes down the tree as drawn: three times from al-6 reaches the nested epic al-4" <|
            \_ ->
                listing background
                    |> pressRow "al-6"
                    |> pressJ
                    |> pressJ
                    |> pressJ
                    |> viewing
                    |> Query.find [ place "focused" ]
                    |> Query.find [ part "id" ]
                    |> Query.has [ exactText "al-4" ]
        ]


typeMarks : Test
typeMarks =
    describe "the mark of a bead's type"
        [ describe "starts the line, after the checkbox and ahead of the id"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listing [ ofType row.kind ]
                                |> viewing
                                |> Query.find [ part row.line ]
                                |> Query.children []
                                |> Expect.all
                                    [ Query.index 0 >> Query.has [ tag "input", attribute (Html.Attributes.type_ "checkbox") ]
                                    , Query.index 1 >> isTypeMark row.mark row.typeName
                                    , Query.index 1 >> drawnAsTag row.asTag
                                    , Query.index 2 >> Query.has [ part "id" ]
                                    ]
                )
                [ { name = "an epic's heading starts with a package", kind = "epic", line = "heading", mark = "📦", typeName = "epic", asTag = False }
                , { name = "a feature's row starts with sparkles", kind = "feature", line = "bead", mark = "✨", typeName = "feature", asTag = False }
                , { name = "a bug's row starts with an insect", kind = "bug", line = "bead", mark = "🐛", typeName = "bug", asTag = False }
                , { name = "a task's row starts with a wrench", kind = "task", line = "bead", mark = "🔧", typeName = "task", asTag = False }
                , { name = "a chore's row starts with a broom", kind = "chore", line = "bead", mark = "🧹", typeName = "chore", asTag = False }
                , { name = "a spike's row starts with a microscope", kind = "spike", line = "bead", mark = "🔬", typeName = "spike", asTag = False }
                , { name = "a story's row starts with a book", kind = "story", line = "bead", mark = "📖", typeName = "story", asTag = False }
                , { name = "a decision's row starts with scales", kind = "decision", line = "bead", mark = "⚖️", typeName = "decision", asTag = False }
                , { name = "a milestone's row starts with a finish flag", kind = "milestone", line = "bead", mark = "🏁", typeName = "milestone", asTag = False }
                , { name = "a row of a type with no emoji starts with a tag holding the type's name", kind = "incident", line = "bead", mark = "incident", typeName = "incident", asTag = True }
                ]
            )
        , test "the \"No epic\" heading carries no mark" <|
            \_ ->
                listing [ crash ]
                    |> viewing
                    |> Query.find [ part "heading" ]
                    |> Query.findAll [ tag "span" ]
                    |> Query.count (Expect.equal 0)
        ]


folding : Test
folding =
    describe "folding a project"
        [ test "a press on a project's name line sends BacklogProjectToggled with its folder" <|
            \_ ->
                viewing foldable
                    |> inSection 0
                    |> Query.find [ tag "button", part "header" ]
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
                [ { name = "its beads are hidden", project = alphaProject, hidden = part "bead" }
                , { name = "the sentence saying its beads could not be listed is hidden", project = { alphaProject | beads = [], error = Just "bd could not list the beads: Error: database is locked" }, hidden = part "failure" }
                , { name = "the sentence saying bd could not tell the ready ones is hidden", project = { alphaProject | readyError = Just "bd could not tell which beads are ready: Error: database is locked" }, hidden = part "failure" }
                , { name = "the line saying docket cannot start sessions there is hidden", project = { alphaProject | startAs = Nothing }, hidden = part "cannot-start" }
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
                        , Query.findAll [ part "bead" ] >> Query.count (Expect.equal 1)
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
                        , Query.findAll [ part "id" ] >> Query.count (Expect.equal 3)
                        ]
        , test "two projects of one name fold apart" <|
            \_ ->
                listingProjects [ alphaProject, { alphaProject | project = "/x/alpha" } ]
                    |> update toggleAlpha
                    |> viewing
                    |> Expect.all
                        [ inSection 0 >> Query.find [ part "header" ] >> Query.has [ ariaExpanded "false" ]
                        , inSection 1 >> Query.find [ part "header" ] >> Query.has [ ariaExpanded "true" ]
                        ]
        , test "a fold outlasts a read of the backlog and a visit to another tab" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> update (backlogOf [ alphaProject, betaProject ])
                    |> update (Main.TabOpened "board")
                    |> update (Main.TabOpened "backlog")
                    |> viewing
                    |> inSection 0
                    |> Query.find [ part "header" ]
                    |> Query.has [ ariaExpanded "false" ]
        , test "j skips a folded project" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> pressJ
                    |> viewing
                    |> Query.find [ place "focused" ]
                    |> Query.find [ part "id" ]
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
                [ { name = "the focused bead of the folded project is no longer focused", before = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/alpha", id = "al-1" }), shown = place "focused", want = 0 }
                , { name = "a focused bead of another project keeps the focus", before = Main.BacklogTabMsg (BacklogTab.BeadFocused { project = "/w/beta", id = "be-1" }), shown = place "focused", want = 1 }
                , { name = "the open choices of a bead of the folded project are closed", before = Main.BacklogTabMsg (BacklogTab.ChoicesOpened { project = "/w/alpha", id = "al-1" }), shown = part "choices", want = 0 }
                , { name = "the open choices of a bead of another project stay open", before = Main.BacklogTabMsg (BacklogTab.ChoicesOpened { project = "/w/beta", id = "be-1" }), shown = part "choices", want = 1 }
                ]
            )
        , test "a fold sends nothing and changes no priority, with a bead's choices open" <|
            \_ ->
                let
                    choosing : Main.Model
                    choosing =
                        update (Main.BacklogTabMsg (BacklogTab.ChoicesOpened { project = "/w/alpha", id = "al-1" })) foldable
                in
                choosing
                    |> Expect.all
                        [ requested toggleAlpha >> Expect.equal []
                        , update toggleAlpha
                            >> update toggleAlpha
                            >> viewing
                            >> Query.find [ part "bead", containing [ exactText "al-1" ] ]
                            >> Expect.all
                                [ Query.find [ part "priority" ] >> Query.has [ exactText "P1" ]
                                , Query.hasNot [ part "unsent" ]
                                ]
                        ]
        , test "ticks outlast a fold and a read of the backlog made while folded" <|
            \_ ->
                let
                    folded : Main.Model
                    folded =
                        foldable
                            |> update (Main.BacklogTabMsg (BacklogTab.BeadTicked { project = "/w/alpha", id = "al-1" }))
                            |> update (Main.BacklogTabMsg (BacklogTab.BeadTicked { project = "/w/alpha", id = "al-2" }))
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
                    foldedOnWork : Main.Model
                    foldedOnWork =
                        update (Main.ProjectToggled "alpha") foldable
                in
                Expect.all
                    [ \_ -> foldedKey "foldedProjects" (update toggleAlpha foldable) |> Expect.equal (Ok Nothing)
                    , \_ -> foldedKey "foldedBacklogProjects" foldedOnWork |> Expect.equal (Ok Nothing)
                    , \_ -> viewing foldedOnWork |> inSection 0 |> Query.find [ part "header" ] |> Query.has [ ariaExpanded "true" ]
                    ]
                    ()
        , test "the snapshot lists the folded projects' folders only while something is folded" <|
            \_ ->
                foldable
                    |> Expect.all
                        [ foldedKey "foldedBacklogProjects" >> Expect.equal (Ok Nothing)
                        , update toggleAlpha >> foldedKey "foldedBacklogProjects" >> Expect.equal (Ok (Just [ "/w/alpha" ]))
                        , update toggleAlpha >> update toggleAlpha >> foldedKey "foldedBacklogProjects" >> Expect.equal (Ok Nothing)
                        ]
        , test "a restored report shows the folds its snapshot held" <|
            \_ ->
                restoring
                    |> update (reportArrives (update toggleAlpha foldable))
                    |> viewing
                    |> inSection 0
                    |> Query.find [ part "header" ]
                    |> Query.has [ ariaExpanded "false" ]
        , test "a snapshot saved without the folds opens with every project unfolded" <|
            \_ ->
                foldable
                    |> update toggleAlpha
                    |> Main.encodeModel
                    |> without [ "foldedBacklogProjects" ]
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map (viewing >> Query.findAll [ part "bead" ] >> Query.count (Expect.equal 3))
                    |> Result.withDefault (Expect.fail "the snapshot did not decode")
        ]


failures : Test
failures =
    describe "a project whose beads could not be read"
        [ test "before the first answer no section is drawn and nothing says there are no beads" <|
            \_ ->
                opened "backlog" Nothing
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ piece "backlog-project" ]
                        , Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                        ]
        , test "a failed list shows its sentence alone on its project, beside another that lists its beads" <|
            \_ ->
                opened "backlog" Nothing
                    |> update (backlogRead (twoProjects listedAlpha failedBeta))
                    |> viewing
                    |> Query.findAll [ piece "backlog-project" ]
                    |> Expect.all
                        [ Query.index 0
                            >> Expect.all
                                [ Query.findAll [ part "bead" ] >> Query.count (Expect.equal 1)
                                , Query.findAll [ part "failure" ] >> Query.count (Expect.equal 0)
                                ]
                        , Query.index 1
                            >> Expect.all
                                [ Query.has [ attribute (Html.Attributes.attribute "data-state" "failed") ]
                                , Query.find [ part "name" ] >> Query.has [ exactText "beta" ]
                                , Query.find [ part "failure" ] >> Query.has [ exactText "bd could not list the beads: Error: database is locked" ]
                                , Query.findAll [ part "group" ] >> Query.count (Expect.equal 0)
                                , Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                                ]
                        ]
        , test "a failed ready shows its sentence on its project and still lists the beads, none marked ready" <|
            \_ ->
                opened "backlog" Nothing
                    |> update (backlogRead (twoProjects unreadyAlpha emptyBeta))
                    |> viewing
                    |> Query.findAll [ piece "backlog-project" ]
                    |> Query.index 0
                    |> Expect.all
                        [ Query.find [ part "failure" ] >> Query.has [ exactText "bd could not tell which beads are ready: Error: database is locked" ]
                        , Query.findAll [ part "bead" ] >> Query.count (Expect.equal 1)
                        , markedReady 0
                        ]
        , test "a failed ready on a project with no beads still shows its sentence" <|
            \_ ->
                opened "backlog" Nothing
                    |> update
                        (Main.BacklogTabMsg
                            (BacklogTab.BacklogLoaded
                                (Ok
                                    { seq = 0
                                    , reportBeads = []
                                    , workspace = ""
                                    , projects =
                                        [ { project = "/w/alpha", name = "alpha", startAs = Nothing, beads = [], error = Nothing, readyError = Just "bd could not tell which beads are ready: Error: database is locked" } ]
                                    }
                                )
                            )
                        )
                    |> viewing
                    |> Query.find [ part "failure" ]
                    |> Query.has [ exactText "bd could not tell which beads are ready: Error: database is locked" ]
        , test "a list failing after it listed a bead shows the sentence in its place, until a read lists it again" <|
            \_ ->
                let
                    failed : Main.Model
                    failed =
                        opened "backlog" Nothing
                            |> update (backlogRead (twoProjects listedAlpha emptyBeta))
                            |> update (backlogRead (twoProjects failedAlpha emptyBeta))
                in
                failed
                    |> Expect.all
                        [ viewing
                            >> Expect.all
                                [ Query.findAll [ part "failure" ] >> Query.count (Expect.equal 1)
                                , Query.findAll [ part "bead" ] >> Query.count (Expect.equal 0)
                                ]
                        , update (backlogRead (twoProjects listedAlpha emptyBeta))
                            >> viewing
                            >> Expect.all
                                [ Query.findAll [ part "failure" ] >> Query.count (Expect.equal 0)
                                , Query.findAll [ part "bead" ] >> Query.count (Expect.equal 1)
                                ]
                        ]
        ]


recording : Test
recording =
    describe "a backlog read in the message history"
        (test "the first answer is recorded when it lists no project"
            (\_ ->
                opened "backlog" Nothing
                    |> update noProjects
                    |> Main.messages
                    |> Expect.equal [ "BacklogLoaded" ]
            )
            :: List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            loaded
                                |> update row.msg
                                |> Main.messages
                                |> Expect.equal row.want
                )
                [ { name = "a read that changes a bead is recorded after the first read"
                  , msg = changedRead
                  , want = [ "BacklogLoaded", "BacklogLoaded" ]
                  }
                , { name = "a read of the backlog already shown is left out"
                  , msg = backlogArrives
                  , want = [ "BacklogLoaded" ]
                  }
                , { name = "a failed read is left out"
                  , msg = Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Err "Cannot reach the server"))
                  , want = [ "BacklogLoaded" ]
                  }
                ]
        )


beside : Test
beside =
    describe "the rest of the page"
        [ test "the backlog page draws no asks and no work tree, and keeps the report button" <|
            \_ ->
                loaded
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> viewing
                    |> Expect.all
                        [ Query.hasNot [ piece "lanes" ]
                        , Query.hasNot [ id "card-c1" ]
                        , Query.hasNot [ piece "work" ]
                        , Query.has [ id "report-button" ]
                        ]
        , test "the board page draws the asks, no work tree and no backlog" <|
            \_ ->
                opened "board" Nothing
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> viewing
                    |> Expect.all
                        [ Query.has [ id "card-c1" ]
                        , Query.hasNot [ piece "work" ]
                        , Query.hasNot [ piece "backlog-project" ]
                        ]
        , test "on the backlog page a card key answers no hidden card" <|
            \_ ->
                loaded
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> update (Main.CardFocused "c1")
                    |> (\m -> Decode.decodeValue (Main.cardKeyDecoder m) keyA)
                    |> Expect.err
        ]


snapshots : Test
snapshots =
    describe "the backlog page in a report"
        [ test "an encoded backlog decodes to the same backlog, every field of its projects, beads and report beads kept" <|
            \_ ->
                let
                    backlog : Backlog.Backlog
                    backlog =
                        { seq = 4
                        , workspace = "~/workspace"
                        , projects =
                            [ { project = "/w/alpha"
                              , name = "alpha"
                              , startAs = Just "alpha-start"
                              , beads = [ { id = "al-1", title = "Fix the login", status = "open", priority = 1, kind = "task", parent = Just "al-9", labels = [ "ui" ], ready = True } ]
                              , error = Just "bd could not list the beads"
                              , readyError = Just "bd did not answer in time"
                              }
                            ]
                        , reportBeads = [ { id = "dk-7", title = "Keep a log", status = "in_progress", error = "docket does not know its project" } ]
                        }
                in
                Backlog.encode backlog
                    |> Decode.decodeValue Backlog.decoder
                    |> Expect.equal (Ok backlog)
        , test "a restored snapshot shows the backlog it held, and sets off no request" <|
            \_ ->
                let
                    arrival : Main.Msg
                    arrival =
                        reportArrives loaded
                in
                restoring
                    |> Expect.all
                        [ requested arrival >> Expect.equal []
                        , update arrival
                            >> viewing
                            >> Expect.all
                                [ Query.findAll [ part "bead" ] >> Query.count (Expect.equal 2)
                                , Query.hasNot [ piece "lanes" ]
                                ]
                        ]
        , test "a snapshot saved without the backlog fields is the board page" <|
            \_ ->
                opened "board" Nothing
                    |> update (Main.BoardLoaded Nothing (Ok busyBoard))
                    |> Main.encodeModel
                    |> without [ "screen", "backlog" ]
                    |> Decode.decodeValue Main.modelDecoder
                    |> Result.map
                        (viewing
                            >> Expect.all
                                [ Query.has [ id "card-c1" ]
                                , Query.hasNot [ piece "backlog-project" ]
                                ]
                        )
                    |> Result.withDefault (Expect.fail "the snapshot did not decode")
        ]


labelTags : Test
labelTags =
    describe "what follows a line's title, with a tag for each label saying what the bead waits for"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        listing [ row.bead ]
                            |> viewing
                            |> Query.find [ part row.line ]
                            |> followsTitle row.want
            )
            [ { name = "a bead labelled \"triage\" shows that tag", bead = labelled [ "triage" ] (item "al-1" 1), line = "bead", want = [ Tag "triage", Status, Priority ] }
            , { name = "a bead labelled \"needs-definition\" shows that tag", bead = labelled [ "needs-definition" ] (item "al-1" 1), line = "bead", want = [ Tag "needs-definition", Status, Priority ] }
            , { name = "a bead labelled \"awaiting-use\" and an area shows the first alone", bead = labelled [ "area:cart", "awaiting-use" ] (item "al-1" 1), line = "bead", want = [ Tag "awaiting-use", Status, Priority ] }
            , { name = "\"triage\" stands ahead of an \"awaiting-use\" listed before it", bead = labelled [ "awaiting-use", "area:cart", "triage" ] (item "al-1" 1), line = "bead", want = [ Tag "triage", Tag "awaiting-use", Status, Priority ] }
            , { name = "all three tags stand in their own order, not that of the labels", bead = labelled [ "awaiting-use", "needs-definition", "triage" ] (item "al-1" 1), line = "bead", want = [ Tag "triage", Tag "needs-definition", Tag "awaiting-use", Status, Priority ] }
            , { name = "a bead with only other labels shows no tag", bead = labelled [ "area:cart", "review:below-bar", "triage-me" ] (item "al-1" 1), line = "bead", want = [ Status, Priority ] }
            , { name = "a bead with no label shows no tag", bead = item "al-1" 1, line = "bead", want = [ Status, Priority ] }
            , { name = "a ready bead keeps \"ready\" ahead of its tags, and \"ready:dispatch\" is no tag", bead = ready (labelled [ "ready:dispatch", "triage" ] (item "al-1" 1)), line = "bead", want = [ Ready, Tag "triage", Status, Priority ] }
            , { name = "an epic's heading shows the same tags in the same order", bead = labelled [ "awaiting-use", "area:cart", "triage" ] phoneApp, line = "heading", want = [ Tag "triage", Tag "awaiting-use", Priority ] }
            , { name = "a ready epic's heading keeps \"ready\" ahead of its tags", bead = ready (labelled [ "needs-definition" ] phoneApp), line = "heading", want = [ Ready, Tag "needs-definition", Priority ] }
            ]
        )


opened : String -> Maybe String -> Main.Model
opened view unsent =
    Main.init { page = "page-1", pageBuild = "build-1", pageCommit = "abc123", report = Nothing, view = view, unsent = unsent, touch = False, connection = Fixtures.connection } |> Tuple.first


loaded : Main.Model
loaded =
    update backlogArrives (opened "backlog" Nothing)


{-| The backlog page after a read listing these beads in the project alpha.
-}
listing : List Backlog.Item -> Main.Model
listing beads =
    update
        (Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok { seq = 0, reportBeads = [], workspace = "", projects = [ { project = "/w/alpha", name = "alpha", startAs = Nothing, beads = beads, error = Nothing, readyError = Nothing } ] })))
        (opened "backlog" Nothing)


toggleAlpha : Main.Msg
toggleAlpha =
    Main.BacklogTabMsg (BacklogTab.BacklogProjectToggled "/w/alpha")


{-| A project of /w a session can be started in, with two beads and a ready epic.
-}
alphaProject : Backlog.Project
alphaProject =
    { project = "/w/alpha"
    , name = "alpha"
    , startAs = Just "alpha"
    , beads = [ item "al-1" 1, item "al-2" 2, ready (epic "al-3" "Sync" 1) ]
    , error = Nothing
    , readyError = Nothing
    }


betaProject : Backlog.Project
betaProject =
    { alphaProject | project = "/w/beta", name = "beta", startAs = Just "beta", beads = [ item "be-1" 1 ] }


backlogOf : List Backlog.Project -> Main.Msg
backlogOf projects =
    Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok { seq = 0, reportBeads = [], workspace = "/w", projects = projects }))


listingProjects : List Backlog.Project -> Main.Model
listingProjects projects =
    update (backlogOf projects) (opened "backlog" Nothing)


foldable : Main.Model
foldable =
    listingProjects [ alphaProject, betaProject ]


inSection : Int -> Query.Single msg -> Query.Single msg
inSection index =
    Query.findAll [ piece "backlog-project" ] >> Query.index index


ariaExpanded : String -> Selector
ariaExpanded value =
    attribute (Html.Attributes.attribute "aria-expanded" value)


{-| A project's name line: a button holding the mark, the name and the count.
-}
nameLineReads : String -> String -> String -> String -> Query.Single msg -> Expect.Expectation
nameLineReads mark expanded name count =
    Query.find [ tag "button", part "header" ]
        >> Expect.all
            [ Query.has [ ariaExpanded expanded, attribute (Html.Attributes.type_ "button") ]
            , Query.children [] >> Query.count (Expect.equal 3)
            , Query.children [] >> Query.index 0 >> Query.has [ exactText mark ]
            , Query.children [] >> Query.index 1 >> Query.has [ part "name", exactText name ]
            , Query.children [] >> Query.index 2 >> Query.has [ part "count", exactText count ]
            ]


foldedKey : String -> Main.Model -> Result Decode.Error (Maybe (List String))
foldedKey field =
    Main.encodeModel >> Decode.decodeValue (Decode.maybe (Decode.field field (Decode.list Decode.string)))


item : String -> Int -> Backlog.Item
item beadId priority =
    { id = beadId
    , title = "Fix the login"
    , status = "open"
    , priority = priority
    , kind = "task"
    , parent = Nothing
    , labels = []
    , ready = False
    }


epic : String -> String -> Int -> Backlog.Item
epic beadId title priority =
    let
        base : Backlog.Item
        base =
            item beadId priority
    in
    { base | title = title, kind = "epic" }


ofType : String -> Backlog.Item
ofType kind =
    let
        base : Backlog.Item
        base =
            item "al-1" 1
    in
    { base | kind = kind }


{-| The element is a type's mark: it shows this, and is named for the type to a
screen reader and in its tooltip.
-}
isTypeMark : String -> String -> Query.Single msg -> Expect.Expectation
isTypeMark shown typeName =
    Query.has
        [ tag "span"
        , attribute (Html.Attributes.attribute "role" "img")
        , attribute (Html.Attributes.attribute "aria-label" typeName)
        , attribute (Html.Attributes.title typeName)
        , exactText shown
        ]


{-| A tag has the class "tag", which tells it from an emoji held to one width.
-}
drawnAsTag : Bool -> Query.Single msg -> Expect.Expectation
drawnAsTag asTag =
    if asTag then
        Query.has [ class "tag" ]

    else
        Query.hasNot [ class "tag" ]


under : String -> Backlog.Item -> Backlog.Item
under parent child =
    { child | parent = Just parent }


ready : Backlog.Item -> Backlog.Item
ready bead =
    { bead | ready = True }


labelled : List String -> Backlog.Item -> Backlog.Item
labelled labels bead =
    { bead | labels = labels }


{-| What a line draws after its title.
-}
type Follower
    = Ready
    | Tag String
    | Status
    | Progress
    | SessionButton String
    | Priority


{-| After the checkbox, type, id and title, the line holds these and nothing
else, for a bead at priority 1.
-}
followsTitle : List Follower -> Query.Single msg -> Expect.Expectation
followsTitle followers line =
    let
        isTag : Follower -> Bool
        isTag follower =
            case follower of
                Tag _ ->
                    True

                _ ->
                    False
    in
    Expect.all
        ((\_ -> line |> Query.children [] |> Query.count (Expect.equal (4 + List.length followers)))
            :: (\_ -> line |> Query.findAll [ class "bead-tag" ] |> Query.count (Expect.equal (List.length (List.filter isTag followers))))
            :: List.indexedMap
                (\index follower _ -> line |> Query.children [] |> Query.index (4 + index) |> Query.has (drawnFollower follower))
                followers
        )
        ()


drawnFollower : Follower -> List Selector
drawnFollower follower =
    case follower of
        Ready ->
            [ part "ready", exactText "ready" ]

        Tag label ->
            [ tag "span", part "label", class "bead-tag", exactText label ]

        Status ->
            [ part "status", exactText "open" ]

        Progress ->
            [ part "status", exactText "in_progress" ]

        SessionButton label ->
            [ tag "button", part "session", attribute (Html.Attributes.attribute "aria-label" (label ++ ", on the Work tab")), exactText label ]

        Priority ->
            [ part "priority", exactText "P1" ]


{-| The element carries this many "ready" marks, each a span reading "ready".
-}
markedReady : Int -> Query.Single msg -> Expect.Expectation
markedReady marks =
    Expect.all
        [ Query.findAll [ part "ready" ] >> Query.count (Expect.equal marks)
        , Query.findAll [ tag "span", part "ready", containing [ exactText "ready" ] ] >> Query.count (Expect.equal marks)
        ]


phoneApp : Backlog.Item
phoneApp =
    epic "al-e" "Phone app" 1


install : Backlog.Item
install =
    item "al-e.1" 2 |> under "al-e"


icon : Backlog.Item
icon =
    item "al-e.1.1" 0 |> under "al-e.1"


crash : Backlog.Item
crash =
    item "al-9" 1


{-| A group as drawn: the beads under no epic, or a level 0 epic as the one item
of a list, with the lines below it, so that a line's list depth is its level + 1.
-}
type Section
    = NoEpic (List Line)
    | Headed String (List Line)


{-| A listed line with the lines below it: a bead's row, or an epic's heading.
-}
type Line
    = Bead String (List Line)
    | Epic String (List Line)


{-| The page's groups in order, each line nested as deep as its level.
-}
drawnAs : List Section -> Query.Single msg -> Expect.Expectation
drawnAs sections page =
    let
        drawn : Query.Multiple msg
        drawn =
            Query.findAll [ part "group" ] page
    in
    Expect.all
        ((\_ -> drawn |> Query.count (Expect.equal (List.length sections)))
            :: List.indexedMap
                (\index section _ -> drawn |> Query.index index |> sectionReads section)
                sections
        )
        ()


sectionReads : Section -> Query.Single msg -> Expect.Expectation
sectionReads section =
    case section of
        NoEpic lines ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 2)
                , Query.children [] >> Query.index 0 >> Query.has [ tag "h3", part "heading", exactText "No epic" ]
                , Query.children [ belowMark ] >> Query.count (Expect.equal 0)
                , Query.children [] >> Query.index 1 >> listReads lines
                ]

        Headed epicId lines ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 1)
                , Query.children [ tag "ul" ] >> Query.count (Expect.equal 1)
                , Query.children [ belowMark ] >> Query.count (Expect.equal 0)
                , Query.children [] >> Query.index 0 >> listReads [ Epic epicId lines ]
                ]


headingReads : String -> Query.Single msg -> Expect.Expectation
headingReads epicId =
    Expect.all
        [ Query.has [ tag "h3", part "heading" ]
        , Query.find [ part "id" ] >> Query.has [ exactText epicId ]
        ]


{-| A bead's row holds one id: its children's rows are not in it.
-}
rowHolds : String -> Query.Single msg -> Expect.Expectation
rowHolds beadId =
    Expect.all
        [ Query.has [ part "bead" ]
        , Query.findAll [ part "id" ] >> Query.count (Expect.equal 1)
        , Query.find [ part "id" ] >> Query.has [ exactText beadId ]
        ]


{-| What stands one level in from an epic or a bead with children.
-}
belowReads : List Line -> Query.Single msg -> Expect.Expectation
belowReads lines =
    if List.isEmpty lines then
        Query.has [ tag "p", belowMark, exactText "No unclosed beads" ]

    else
        Expect.all [ Query.has [ belowMark ], listReads lines ]


listReads : List Line -> Query.Single msg -> Expect.Expectation
listReads lines list =
    Expect.all
        ((\_ -> list |> Query.has [ tag "ul" ])
            :: (\_ -> list |> Query.children [] |> Query.count (Expect.equal (List.length lines)))
            :: List.indexedMap
                (\index line _ -> list |> Query.children [ tag "li" ] |> Query.index index |> lineReads line)
                lines
        )
        ()


lineReads : Line -> Query.Single msg -> Expect.Expectation
lineReads line =
    case line of
        Bead beadId [] ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 1)
                , Query.children [] >> Query.index 0 >> rowHolds beadId
                ]

        Bead beadId lines ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 2)
                , Query.children [] >> Query.index 0 >> rowHolds beadId
                , Query.children [] >> Query.index 1 >> belowReads lines
                ]

        Epic epicId lines ->
            Expect.all
                [ Query.children [] >> Query.count (Expect.equal 2)
                , Query.children [] >> Query.index 0 >> headingReads epicId
                , Query.children [] >> Query.index 1 >> belowReads lines
                ]


{-| The beads of the story's background, as the reply lists them.
-}
background : List Backlog.Item
background =
    [ epic "al-1" "Phone app" 1
    , item "al-2" 1 |> under "al-1"
    , item "al-3" 1 |> under "al-2"
    , epic "al-4" "Offline" 1 |> under "al-1"
    , item "al-5" 1 |> under "al-4"
    , ready (item "al-6" 1 |> under "al-1")
    , item "al-7" 1
    , item "al-8" 1 |> under "al-7"
    , ready (item "al-9" 1 |> under "al-99")
    , ready (epic "al-10" "Sync" 1)
    ]


{-| The group of the background's epic al-1.
-}
backgroundEpic : Section
backgroundEpic =
    Headed "al-1" [ Bead "al-6" [], Bead "al-2" [ Bead "al-3" [] ], Epic "al-4" [ Bead "al-5" [] ] ]


offline : Backlog.Item
offline =
    epic "al-e.2" "Offline" 2 |> under "al-e"


pressRow : String -> Main.Model -> Main.Model
pressRow beadId model =
    viewing model
        |> Query.find [ part "bead", containing [ exactText beadId ] ]
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.map (\msg -> update msg model)
        |> Result.withDefault model


pressJ : Main.Model -> Main.Model
pressJ =
    pressKey "j"


pressKey : String -> Main.Model -> Main.Model
pressKey key model =
    Decode.decodeValue (Main.cardKeyDecoder model) (keydown key)
        |> Result.map (\msg -> update msg model)
        |> Result.withDefault model


{-| A page loading the report r1.
-}
restoring : Main.Model
restoring =
    Main.init { page = "page-2", pageBuild = "build-1", pageCommit = "abc123", report = Just "r1", view = "board", unsent = Nothing, touch = False, connection = Fixtures.connection } |> Tuple.first


{-| The arrival of a report filed from this page.
-}
reportArrives : Main.Model -> Main.Msg
reportArrives filed =
    Main.ReportLoaded
        (Ok
            { messages = []
            , scroll = { x = 0, y = 0 }
            , model = Decode.decodeValue Main.modelDecoder (Main.encodeModel filed) |> Result.toMaybe
            }
        )


backlogArrives : Main.Msg
backlogArrives =
    backlogRead backlogJson


noProjects : Main.Msg
noProjects =
    Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Ok { seq = 0, reportBeads = [], workspace = "", projects = [] }))


changedRead : Main.Msg
changedRead =
    backlogRead (String.replace "\"open\"" "\"blocked\"" backlogJson)


grownRead : Main.Msg
grownRead =
    backlogRead
        (String.replace "\"ready\":false}\n        ]}"
            "\"ready\":false},{\"id\":\"al-3\",\"title\":\"Ship it\",\"status\":\"open\",\"priority\":3,\"type\":\"task\",\"labels\":[],\"ready\":false}\n        ]}"
            backlogJson
        )


backlogRead : String -> Main.Msg
backlogRead json =
    Main.BacklogTabMsg (BacklogTab.BacklogLoaded (Decode.decodeString Backlog.decoder json |> Result.mapError Decode.errorToString))


backlogJson : String
backlogJson =
    """{"projects":[
        {"project":"/w/alpha","name":"alpha","beads":[
            {"id":"al-2","title":"Pick a font","status":"in_progress","priority":2,"type":"task","labels":[],"ready":false},
            {"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","parent":"al-9","labels":["ui"],"ready":false}
        ]},
        {"project":"/w/beta","name":"beta","beads":[]}
    ]}"""


twoProjects : String -> String -> String
twoProjects alpha beta =
    "{\"projects\":[" ++ alpha ++ "," ++ beta ++ "]}"


listedAlpha : String
listedAlpha =
    """{"project":"/w/alpha","name":"alpha","beads":[{"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","labels":[],"ready":false}]}"""


failedAlpha : String
failedAlpha =
    """{"project":"/w/alpha","name":"alpha","beads":[],"error":"bd could not list the beads: Error: database is locked"}"""


unreadyAlpha : String
unreadyAlpha =
    """{"project":"/w/alpha","name":"alpha","beads":[{"id":"al-1","title":"Fix the login","status":"open","priority":1,"type":"task","labels":["ready:dispatch"],"ready":false}],"readyError":"bd could not tell which beads are ready: Error: database is locked"}"""


emptyBeta : String
emptyBeta =
    """{"project":"/w/beta","name":"beta","beads":[]}"""


failedBeta : String
failedBeta =
    """{"project":"/w/beta","name":"beta","beads":[],"error":"bd could not list the beads: Error: database is locked"}"""


busyBoard : Board.Board
busyBoard =
    let
        base : Board.Board
        base =
            Fixtures.board
    in
    { base
        | units =
            [ { unit = "dk-1"
              , project = "docket"
              , title = "A title"
              , standing = "working"
              , step = "a step"
              , waitingOn = ""
              , until = ""
              , why = "a why"
              , stopped = False
              , branch = ""
              , land = ""
              , leftovers = []
              , session = "s1"
              , sessionName = ""
              , progress = Nothing
              }
            ]
    }


storedPick : String
storedPick =
    """[{"id":"page-0:1","card":"c1","action":{"type":"pick","answer":"8080"},"before":{"status":"open","answer":""},"shows":{"status":"answered","answer":"8080"}}]"""


readBoard : ( String, String )
readBoard =
    ( "GET", "/api/board" )


readBacklog : ( String, String )
readBacklog =
    ( "GET", "/api/backlog" )


requested : Main.Msg -> Main.Model -> List ( String, String )
requested msg m =
    Main.requestsFor m msg |> List.map (\r -> ( r.method, r.url ))


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


rowReads : String -> String -> String -> String -> Query.Single msg -> Expect.Expectation
rowReads bead title status priority =
    Expect.all
        [ Query.find [ part "id" ] >> Query.has [ exactText bead ]
        , Query.find [ part "title" ] >> Query.has [ exactText title ]
        , Query.find [ part "status" ] >> Query.has [ exactText status ]
        , Query.find [ part "priority" ] >> Query.has [ exactText priority ]
        ]


keyA : Encode.Value
keyA =
    keydown "a"


keydown : String -> Encode.Value
keydown key =
    Encode.object
        [ ( "key", Encode.string key )
        , ( "ctrlKey", Encode.bool False )
        , ( "altKey", Encode.bool False )
        , ( "metaKey", Encode.bool False )
        , ( "shiftKey", Encode.bool False )
        , ( "repeat", Encode.bool False )
        , ( "target", Encode.object [ ( "tagName", Encode.string "BODY" ), ( "isContentEditable", Encode.bool False ) ] )
        ]


without : List String -> Encode.Value -> Encode.Value
without names value =
    Decode.decodeValue (Decode.keyValuePairs Decode.value) value
        |> Result.withDefault []
        |> List.filter (\( name, _ ) -> not (List.member name names))
        |> Encode.object


piece : String -> Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


place : String -> Selector
place name =
    attribute (Html.Attributes.attribute "data-place" name)


belowMark : Selector
belowMark =
    attribute (Html.Attributes.attribute "data-below" "")
