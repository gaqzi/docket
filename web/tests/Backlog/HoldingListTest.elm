module Backlog.HoldingListTest exposing (suite)

{-| The list of what holds the backlog back, on the backlog page.
-}

import Backlog.BacklogFixtures exposing (backlogRead, loaded, opened, toggleAlpha)
import Backlog.BacklogSection as BacklogSection
import Expect
import Fixtures exposing (emptyBacklog, emptyProject)
import Json.Decode as Decode
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot.Backlog as Backlog
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, exactText, tag, text)
import TestPage exposing (boardLoaded, update, viewing)
import TestQuery exposing (dataPart, dataPiece)


suite : Test
suite =
    describe "what holds the backlog back"
        [ listing
        , errors
        , absence
        , kept
        ]


listing : Test
listing =
    describe "the list"
        [ test "it stands headed below the scheduler's switch and above the first project" <|
            \_ ->
                drawn [ alpha ] (Just [ entry "/w/alpha" "al-1" 2 ])
                    |> update (boardLoaded Fixtures.board)
                    |> viewing
                    |> Query.children []
                    |> Expect.all
                        [ Query.index -3 >> Query.has [ class "scheduler" ]
                        , Query.index -2
                            >> Expect.all
                                [ Query.has [ dataPiece "holding" ]
                                , Query.find [ tag "h2" ] >> Query.has [ exactText "Holding the backlog back" ]
                                ]
                        , Query.index -1 >> Query.has [ dataPiece "backlog-project" ]
                        ]
        , test "an entry's line has its id, title and number behind" <|
            \_ ->
                drawn [ alpha ] (Just [ entry "/w/alpha" "al-1" 2, entry "/w/alpha" "al-5" 1 ])
                    |> viewing
                    |> Query.findAll [ dataPart "entry" ]
                    |> Expect.all
                        [ Query.index 0 >> lineReads [ "al-1", "Fix fonts", "2 behind" ]
                        , Query.index 1 >> lineReads [ "al-5", "Fix fonts", "1 behind" ]
                        ]
        , test "an entry's line reads its state and reason after the number behind" <|
            \_ ->
                let
                    stalled : Backlog.Entry
                    stalled =
                        entry "/w/alpha" "al-1" 2
                in
                drawn [ alpha ] (Just [ { stalled | standing = Just { state = "stuck", reason = "blocked by hand" } } ])
                    |> viewing
                    |> Query.find [ dataPart "entry" ]
                    |> lineReads [ "al-1", "Fix fonts", "2 behind", "· stuck: blocked by hand" ]
        , test "an entry with nothing behind it has no number and no button" <|
            \_ ->
                let
                    alone : Backlog.Entry
                    alone =
                        entry "/w/alpha" "al-1" 0
                in
                drawn [ alpha ] (Just [ { alone | standing = Just { state = "stuck", reason = "awaits your use" } } ])
                    |> viewing
                    |> Query.find [ dataPart "entry" ]
                    |> Expect.all
                        [ lineReads [ "al-1", "Fix fonts", "· stuck: awaits your use" ]
                        , Query.hasNot [ tag "button" ]
                        ]
        , test "with entries of more than one project each line names its project after the title" <|
            \_ ->
                drawn [ alpha, shop ] (Just [ entry "/w/alpha" "al-1" 2, entry "/w/shop" "sh-1" 1 ])
                    |> viewing
                    |> Query.findAll [ dataPart "entry" ]
                    |> Expect.all
                        [ Query.index 0 >> lineReads [ "al-1", "Fix fonts", "alpha", "2 behind" ]
                        , Query.index 1 >> lineReads [ "sh-1", "Fix fonts", "shop", "1 behind" ]
                        ]
        , test "with entries of one project of two no line names it" <|
            \_ ->
                drawn [ alpha, shop ] (Just [ entry "/w/shop" "sh-1" 1 ])
                    |> viewing
                    |> Query.find [ dataPart "entry" ]
                    |> lineReads [ "sh-1", "Fix fonts", "1 behind" ]
        , test "an entry's id opens the bead in its project" <|
            \_ ->
                drawn [ alpha, shop ] (Just [ entry "/w/shop" "sh-1" 1 ])
                    |> viewing
                    |> Query.find [ dataPart "entry" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ModalsMsg (Modals.BeadOpened "sh-1" "/w/shop"))
        , test "text in Find by label and a folded project leave it as it is" <|
            \_ ->
                drawn [ alpha ] (Just [ entry "/w/alpha" "al-1" 2 ])
                    |> update toggleAlpha
                    |> update (Page.BacklogSectionMsg (BacklogSection.BacklogLabelsTyped "nothing has this"))
                    |> viewing
                    |> Query.find [ dataPart "entry" ]
                    |> lineReads [ "al-1", "Fix fonts", "2 behind" ]
        , test "with no entry and no error it is one line" <|
            \_ ->
                drawn [ alpha ] (Just [])
                    |> viewing
                    |> Query.find [ dataPiece "holding" ]
                    |> Expect.all
                        [ Query.children [] >> Query.count (Expect.equal 1)
                        , Query.has [ text "Nothing is holding the backlog back." ]
                        ]
        ]


errors : Test
errors =
    describe "a project that could not be read"
        [ test "its sentence shows in the list, which does not say nothing holds" <|
            \_ ->
                drawn [ { alpha | error = Just "bd could not list the beads: locked" } ] (Just [])
                    |> viewing
                    |> Query.find [ dataPiece "holding" ]
                    |> Expect.all
                        [ Query.find [ dataPart "failure" ] >> Query.has [ exactText "bd could not list the beads: locked" ]
                        , Query.hasNot [ text "Nothing is holding" ]
                        , Query.hasNot [ tag "ul" ]
                        ]
        , test "with more than one project each sentence names its project, above the entries" <|
            \_ ->
                drawn
                    [ { alpha | readyError = Just "bd could not tell which beads are ready: locked" }
                    , { shop | error = Just "bd could not list the beads: locked" }
                    ]
                    (Just [ entry "/w/alpha" "al-1" 1 ])
                    |> viewing
                    |> Query.find [ dataPiece "holding" ]
                    |> Expect.all
                        [ Query.findAll [ dataPart "failure" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ exactText "alpha: bd could not tell which beads are ready: locked" ]
                                , Query.index 1 >> Query.has [ exactText "shop: bd could not list the beads: locked" ]
                                ]
                        , Query.findAll [ dataPart "entry" ] >> Query.count (Expect.equal 1)
                        ]
        ]


absence : Test
absence =
    describe "no list"
        (List.map
            (\row ->
                test row.name <|
                    \_ ->
                        row.page
                            |> viewing
                            |> Query.hasNot [ dataPiece "holding" ]
            )
            [ { name = "before the first backlog has arrived", page = opened "backlog" Nothing }
            , { name = "when the backlog has no project", page = drawn [] (Just []) }
            , { name = "for a reply without holding", page = drawn [ alpha ] Nothing }
            ]
        )


kept : Test
kept =
    describe "the kept backlog"
        [ test "a reply's list is read, rows behind included, and kept with the backlog" <|
            \_ ->
                let
                    read : Result Decode.Error Backlog.Backlog
                    read =
                        Decode.decodeString Backlog.decoder
                            """{"projects":[],"holding":[{"project":"/w/alpha","id":"al-1","title":"Fix fonts","state":"stuck","reason":"blocked by hand","behind":[{"id":"al-2","title":"Pick a font","under":"al-1"}]},{"project":"/w/alpha","id":"al-3","title":"Ship it","behind":[]}]}"""

                    want : Maybe (List Backlog.Entry)
                    want =
                        Just
                            [ { project = "/w/alpha", id = "al-1", title = "Fix fonts", standing = Just { state = "stuck", reason = "blocked by hand" }, behind = [ { id = "al-2", title = "Pick a font", under = "al-1" } ] }
                            , { project = "/w/alpha", id = "al-3", title = "Ship it", standing = Nothing, behind = [] }
                            ]
                in
                read
                    |> Result.map (\backlog -> ( backlog.holding, Decode.decodeValue Backlog.decoder (Backlog.encode backlog) |> Result.map .holding ))
                    |> Expect.equal (Ok ( want, Ok want ))
        , test "a backlog kept before the list has none" <|
            \_ ->
                Decode.decodeString Backlog.decoder """{"projects":[]}"""
                    |> Result.map (\backlog -> ( backlog.holding, Decode.decodeValue Backlog.decoder (Backlog.encode backlog) |> Result.map .holding ))
                    |> Expect.equal (Ok ( Nothing, Ok Nothing ))
        , test "a read that changes the list alone is recorded" <|
            \_ ->
                loaded
                    |> update (backlogRead """{"projects":[],"holding":[]}""")
                    |> update (backlogRead """{"projects":[],"holding":[{"project":"/w/alpha","id":"al-1","title":"Fix fonts","behind":[]}]}""")
                    |> Page.messages
                    |> Expect.equal [ "BacklogLoaded", "BacklogLoaded", "BacklogLoaded" ]
        ]


alpha : Backlog.Project
alpha =
    emptyProject


shop : Backlog.Project
shop =
    { emptyProject | project = "/w/shop", name = "shop" }


{-| An entry with that many beads behind it.
-}
entry : String -> String -> Int -> Backlog.Entry
entry project beadId count =
    { project = project
    , id = beadId
    , title = "Fix fonts"
    , standing = Nothing
    , behind = List.repeat count { id = "al-9", title = "Ship it", under = beadId }
    }


drawn : List Backlog.Project -> Maybe (List Backlog.Entry) -> Page.Model
drawn projects holding =
    update
        (Page.BacklogSectionMsg (BacklogSection.BacklogLoaded (Ok { emptyBacklog | projects = projects, holding = holding })))
        (opened "backlog" Nothing)


{-| The line's parts, in their order, each reading that.
-}
lineReads : List String -> Query.Single msg -> Expect.Expectation
lineReads parts =
    Query.children []
        >> Expect.all
            (Query.count (Expect.equal (List.length parts))
                :: List.indexedMap (\index part -> Query.index index >> Query.has [ text part ]) parts
            )
