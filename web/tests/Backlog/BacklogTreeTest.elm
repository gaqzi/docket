module Backlog.BacklogTreeTest exposing (suite)

import Backlog.BacklogFixtures exposing (Follower(..), Line(..), Section(..), backlogJson, backlogRead, drawnAs, epic, followsTitle, icon, install, item, labelled, listing, loaded, markedReady, phoneApp, pressJ, ready, under)
import Backlog.BacklogSection as BacklogSection
import Expect
import Html.Attributes
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, containing, exactText, tag)
import TestPage exposing (update, viewing)
import TestQuery exposing (dataPart, dataPiece, dataPlace)


suite : Test
suite =
    describe "BacklogTree"
        [ drawing
        , grouping
        , awaitingUse
        , tree
        , typeMarks
        , labelTags
        ]


drawing : Test
drawing =
    describe "a loaded backlog"
        [ test "each project has a section headed by its name, in the order given" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ tag "section", dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "alpha" ]
                        , Query.index 1 >> Query.find [ dataPart "name" ] >> Query.has [ exactText "beta" ]
                        ]
        , test "a bead's row shows its id, title, status and priority, and the rows keep the server's order" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ dataPart "bead" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> rowReads "al-2" "Pick a font" "in_progress" "P2"
                        , Query.index 1 >> rowReads "al-1" "Fix the login" "open" "P1"
                        ]
        , test "a project with no beads says so" <|
            \_ ->
                viewing loaded
                    |> Query.findAll [ dataPiece "backlog-project" ]
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ containing [ exactText "No unclosed beads" ] ]
                        , Query.index 0 >> Query.hasNot [ containing [ exactText "No unclosed beads" ] ]
                        ]
        , test "pressing a bead's id opens the bead with its project" <|
            \_ ->
                viewing loaded
                    |> Query.find [ tag "a", dataPart "bead-link", containing [ exactText "al-1" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "al-1" "/w/alpha"))
        , test "a failed read keeps the backlog last shown" <|
            \_ ->
                loaded
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Err "Cannot reach the server")))
                    |> viewing
                    |> Query.findAll [ dataPart "bead" ]
                    |> Query.count (Expect.equal 2)
        , test "a later read holding a new bead draws it" <|
            \_ ->
                loaded
                    |> update grownRead
                    |> viewing
                    |> Query.findAll [ dataPart "bead" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 3)
                        , Query.index 2 >> rowReads "al-3" "Ship it" "open" "P3"
                        ]
        , test "an opened bead is drawn in the bead panel over the backlog" <|
            \_ ->
                loaded
                    |> update (Page.ModalsMsg (Modals.BeadOpened "al-1" "/w/alpha"))
                    |> viewing
                    |> Expect.all
                        [ Query.find [ dataPiece "bead-panel" ] >> Query.find [ dataPart "id" ] >> Query.has [ exactText "al-1" ]
                        , Query.findAll [ dataPart "bead" ] >> Query.count (Expect.equal 2)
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
                                    [ Query.find [ dataPart "heading" ] >> markedReady row.heading
                                    , Query.findAll [ dataPart "bead" ] >> Query.index 0 >> markedReady row.first
                                    , Query.findAll [ dataPart "bead" ] >> Query.index 1 >> markedReady row.second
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
                    |> Query.find [ dataPart "group" ]
                    |> Query.find [ dataPart "heading" ]
                    |> Expect.all
                        [ Query.find [ dataPart "id" ] >> Query.has [ exactText "al-e" ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Phone app" ]
                        , Query.find [ dataPart "priority" ] >> Query.has [ exactText "P1" ]
                        ]
        , test "pressing the id in an epic's heading opens the epic with its project" <|
            \_ ->
                listing [ phoneApp ]
                    |> viewing
                    |> Query.find [ dataPart "heading" ]
                    |> Query.find [ tag "a", dataPart "bead-link", containing [ exactText "al-e" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "al-e" "/w/alpha"))
        , test "a nested epic's heading shows what any epic's does, and no status" <|
            \_ ->
                listing [ phoneApp, offline ]
                    |> viewing
                    |> Query.find [ dataPart "heading", containing [ exactText "al-e.2" ] ]
                    |> Expect.all
                        [ Query.has [ tag "input", attribute (Html.Attributes.type_ "checkbox") ]
                        , Query.find [ dataPart "type" ] >> isTypeMark "📦" "epic"
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Offline" ]
                        , Query.find [ dataPart "priority" ] >> Query.has [ exactText "P2" ]
                        , Query.findAll [ dataPart "status" ] >> Query.count (Expect.equal 0)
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
                    |> Query.findAll [ dataPlace "focused" ]
                    |> Expect.all
                        [ Query.count (Expect.equal 1)
                        , Query.index 0 >> Query.find [ dataPart "id" ] >> Query.has [ exactText "al-2" ]
                        ]
        , test "j goes down the tree as drawn: three times from al-6 reaches the nested epic al-4" <|
            \_ ->
                listing background
                    |> pressRow "al-6"
                    |> pressJ
                    |> pressJ
                    |> pressJ
                    |> viewing
                    |> Query.find [ dataPlace "focused" ]
                    |> Query.find [ dataPart "id" ]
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
                                |> Query.find [ dataPart row.line ]
                                |> Query.children []
                                |> Expect.all
                                    [ Query.index 0 >> Query.has [ tag "input", attribute (Html.Attributes.type_ "checkbox") ]
                                    , Query.index 1 >> isTypeMark row.mark row.typeName
                                    , Query.index 1 >> drawnAsTag row.asTag
                                    , Query.index 2 >> Query.has [ dataPart "id" ]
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
                    |> Query.find [ dataPart "heading" ]
                    |> Query.findAll [ tag "span" ]
                    |> Query.count (Expect.equal 0)
        ]


awaitingUse : Test
awaitingUse =
    describe "the beads that await use"
        [ describe "stand in a group of their own, ahead of every other"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            listing row.beads
                                |> viewing
                                |> drawnAs row.want
                )
                [ { name = "a bead that awaits use is listed first and not under its epic, which reads how many it has there"
                  , beads = [ crash, phoneApp, awaits install ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-e.1" ], NoEpic [ Bead "al-9" [] ], HeadedReading "al-e" "1 awaiting use" ]
                  }
                , { name = "they keep the server's order, by priority and then id, a ready one too"
                  , beads = [ awaits (item "al-4" 0), awaits (item "al-2" 1), awaits (ready (item "al-3" 1)) ]
                  , want = [ AwaitingUse "Awaiting use (3)" [ "al-4", "al-2", "al-3" ] ]
                  }
                , { name = "an epic with another bead lists that one and counts nothing"
                  , beads = [ phoneApp, awaits install, item "al-e.2" 2 |> under "al-e" ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-e.1" ], Headed "al-e" [ Bead "al-e.2" [] ] ]
                  }
                , { name = "the beads under one stay in its epic's group, one level up, in its place"
                  , beads = [ phoneApp, item "al-e.0" 1 |> under "al-e", awaits install, item "al-e.2" 2 |> under "al-e", item "al-e.1.1" 3 |> under "al-e.1", ready (item "al-e.1.2" 3 |> under "al-e.1") ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-e.1" ], Headed "al-e" [ Bead "al-e.0" [], Bead "al-e.1.2" [], Bead "al-e.1.1" [], Bead "al-e.2" [] ] ]
                  }
                , { name = "a ready one leaves its place among the ready beads to those under it"
                  , beads = [ phoneApp, item "al-e.0" 1 |> under "al-e", ready (awaits install), item "al-e.1.1" 3 |> under "al-e.1" ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-e.1" ], Headed "al-e" [ Bead "al-e.1.1" [], Bead "al-e.0" [] ] ]
                  }
                , { name = "one under another is listed beside it, and their epic counts both"
                  , beads = [ awaits icon, phoneApp, awaits install ]
                  , want = [ AwaitingUse "Awaiting use (2)" [ "al-e.1.1", "al-e.1" ], HeadedReading "al-e" "2 awaiting use" ]
                  }
                , { name = "a nested epic counts its own"
                  , beads = [ phoneApp, offline, awaits (item "al-e.2.1" 3 |> under "al-e.2") ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-e.2.1" ], Headed "al-e" [ EpicReading "al-e.2" "1 awaiting use" ] ]
                  }
                , { name = "the beads under one with no epic stay under \"No epic\""
                  , beads = [ awaits (item "al-7" 1), item "al-8" 1 |> under "al-7", crash ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-7" ], NoEpic [ Bead "al-8" [], Bead "al-9" [] ] ]
                  }
                , { name = "in a ring of parents each is listed once"
                  , beads = [ awaits (item "al-11" 1 |> under "al-12"), item "al-12" 1 |> under "al-11" ]
                  , want = [ AwaitingUse "Awaiting use (1)" [ "al-11" ], NoEpic [ Bead "al-12" [] ] ]
                  }
                , { name = "an epic with the label stays a heading"
                  , beads = [ awaits phoneApp, install ]
                  , want = [ Headed "al-e" [ Bead "al-e.1" [] ] ]
                  }
                ]
            )
        , test "a press on the id of one opens it with its project" <|
            \_ ->
                listing [ phoneApp, awaits install ]
                    |> viewing
                    |> Query.find [ tag "a", dataPart "bead-link", containing [ exactText "al-e.1" ] ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "al-e.1" "/w/alpha"))
        , test "j goes to the first of them first" <|
            \_ ->
                listing [ crash, phoneApp, awaits install ]
                    |> pressJ
                    |> viewing
                    |> Query.find [ dataPlace "focused" ]
                    |> Query.find [ dataPart "id" ]
                    |> Query.has [ exactText "al-e.1" ]
        ]


awaits : Backlog.Item -> Backlog.Item
awaits =
    labelled [ "awaiting-use" ]


labelTags : Test
labelTags =
    describe "what follows a line's title, with a tag for each label saying what the bead waits for"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        listing [ row.bead ]
                            |> viewing
                            |> Query.find [ dataPart row.line ]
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


crash : Backlog.Item
crash =
    item "al-9" 1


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


pressRow : String -> Page.Model -> Page.Model
pressRow beadId model =
    viewing model
        |> Query.find [ dataPart "bead", containing [ exactText beadId ] ]
        |> Event.simulate Event.click
        |> Event.toResult
        |> Result.map (\msg -> update msg model)
        |> Result.withDefault model


grownRead : Page.Msg
grownRead =
    backlogRead
        (String.replace "\"ready\":false}\n        ]}"
            "\"ready\":false},{\"id\":\"al-3\",\"title\":\"Ship it\",\"status\":\"open\",\"priority\":3,\"type\":\"task\",\"labels\":[],\"ready\":false}\n        ]}"
            backlogJson
        )


rowReads : String -> String -> String -> String -> Query.Single msg -> Expect.Expectation
rowReads bead title status priority =
    Expect.all
        [ Query.find [ dataPart "id" ] >> Query.has [ exactText bead ]
        , Query.find [ dataPart "title" ] >> Query.has [ exactText title ]
        , Query.find [ dataPart "status" ] >> Query.has [ exactText status ]
        , Query.find [ dataPart "priority" ] >> Query.has [ exactText priority ]
        ]
