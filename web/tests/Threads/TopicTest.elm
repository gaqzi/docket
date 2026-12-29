module Threads.TopicTest exposing (suite)

{-| A topic's heading over the sources of a stack that are part of it. The order
those sources stand in is PageOrderTest's.
-}

import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Main
import Page.BeadTitles as BeadTitles
import Page.Page as Page
import State.Snapshot as Snapshot
import State.Snapshot.Bead exposing (Bead)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (all, class, containing, exactClassName, exactText)
import TestPage exposing (apply, viewing)
import TestQuery exposing (Child(..), childrenAre, dataPart, dataPiece)


suite : Test
suite =
    describe "a topic"
        [ headings
        , titles
        ]


headings : Test
headings =
    describe "its heading"
        [ test "stands over its sources, which are indented, and not over the source after them" <|
            \_ ->
                opened three
                    |> drawn
                        [ Under "dk-mt7" "dk-mt7.3", Within "dk-mt7.4", Plain "dk-47j.1" ]
        , test "is repeated over a card that arrives while the page is open, until a reload" <|
            \_ ->
                Expect.all
                    [ \() ->
                        opened three
                            |> apply [ TestPage.boardChanged { snapshot | seq = 2, sessions = [ stackOf four ] } ]
                            |> drawn
                                [ Under "dk-mt7" "dk-mt7.3", Within "dk-mt7.4", Plain "dk-47j.1", Under "dk-mt7" "dk-mt7.5" ]
                    , \() ->
                        opened four
                            |> drawn
                                [ Under "dk-mt7" "dk-mt7.3", Within "dk-mt7.4", Within "dk-mt7.5", Plain "dk-47j.1" ]
                    ]
                    ()
        , test "is not drawn for a topic whose only source has its name" <|
            \_ ->
                opened [ cardOf "c1" "dk-mt7" "dk-mt7", cardOf "c2" "" "dk-47j.1" ]
                    |> drawn [ Plain "dk-mt7", Plain "dk-47j.1" ]
        , test "is drawn when a source of another name stands beside the one with its name" <|
            \_ ->
                opened [ cardOf "c1" "dk-mt7" "dk-mt7", cardOf "c2" "dk-mt7" "dk-mt7.3" ]
                    |> drawn [ Under "dk-mt7" "dk-mt7", Within "dk-mt7.3" ]
        , test "stands over each of two topics" <|
            \_ ->
                opened [ cardOf "c1" "dk-mt7" "dk-mt7.3", cardOf "c2" "dk-47j" "dk-47j.1" ]
                    |> drawn [ Under "dk-mt7" "dk-mt7.3", Under "dk-47j" "dk-47j.1" ]
        ]


titles : Test
titles =
    describe "the title of its bead"
        [ test "is shown in its heading" <|
            \_ ->
                opened three
                    |> apply [ titled "dk-mt7" "Group what belongs together" ]
                    |> drawn
                        [ Under "dk-mt7: Group what belongs together" "dk-mt7.3", Within "dk-mt7.4", Plain "dk-47j.1" ]
        , test "is asked for before its sources' titles" <|
            \_ ->
                List.foldl
                    (\msg ( model, asked ) -> ( TestPage.update msg model, asked ++ [ List.length (Main.requestsFor model msg) ] ))
                    ( TestPage.fresh, [] )
                    [ TestPage.boardLoaded { snapshot | sessions = [ stackOf three ] }
                    , titled "dk-mt7" "Topic"
                    , titled "dk-mt7.3" "Third"
                    , titled "dk-mt7.4" "Fourth"
                    , titled "dk-47j.1" "First"
                    ]
                    |> Tuple.second
                    |> Expect.equal [ 1, 1, 1, 1, 0 ]
        , test "is not asked for when the topic is no bead" <|
            \_ ->
                Main.requestsFor TestPage.fresh
                    (TestPage.boardLoaded { snapshot | sessions = [ stackOf [ cardOf "c1" "the docs" "readme" ] ] })
                    |> Expect.equal []
        ]


{-| What stands in a stack: a source by its name, first under a topic's heading,
further down under it, or under none.
-}
type Drawn
    = Under String String
    | Within String
    | Plain String


{-| The stack holds these sources and headings, and nothing else between its
heading and its Send button but the empty seats.
-}
drawn : List Drawn -> Page.Model -> Expect.Expectation
drawn want model =
    let
        seats : Drawn -> List Child
        seats shown =
            case shown of
                Under heading name ->
                    [ Holds (all [ dataPart "topic", exactText heading ]), source "src under-topic" name ]

                Within name ->
                    [ Empty, source "src under-topic" name ]

                Plain name ->
                    [ Empty, source "src" name ]

        source : String -> String -> Child
        source className name =
            Holds (all [ exactClassName className, containing [ dataPart "source-name", exactText name ] ])
    in
    viewing model
        |> Query.find [ dataPiece "stack" ]
        |> childrenAre
            (Holds (class "shead")
                :: Empty
                :: Empty
                :: List.concatMap seats want
                ++ [ Holds (dataPiece "send"), Holds (dataPart "remove") ]
            )


snapshot : Snapshot.Snapshot
snapshot =
    { emptyBoard | prefixes = [ "dk" ] }


opened : List Snapshot.Card -> Page.Model
opened cards =
    TestPage.fresh |> apply [ TestPage.boardLoaded { snapshot | sessions = [ stackOf cards ] } ]


stackOf : List Snapshot.Card -> Snapshot.Session
stackOf cards =
    { emptySession | cards = cards }


cardOf : String -> String -> String -> Snapshot.Card
cardOf id topic source =
    let
        card : Snapshot.Card
        card =
            Fixtures.card
    in
    { card | id = id, topic = topic, source = source }


three : List Snapshot.Card
three =
    [ cardOf "c1" "dk-mt7" "dk-mt7.3", cardOf "c2" "" "dk-47j.1", cardOf "c3" "dk-mt7" "dk-mt7.4" ]


four : List Snapshot.Card
four =
    three ++ [ cardOf "c4" "dk-mt7" "dk-mt7.5" ]


titled : String -> String -> Page.Msg
titled id title =
    Page.BeadTitlesMsg (BeadTitles.BeadTitled id (Ok (bead id title)))


bead : String -> String -> Bead
bead id title =
    { id = id
    , title = title
    , status = "open"
    , description = Nothing
    , design = Nothing
    , acceptanceCriteria = Nothing
    , notes = Nothing
    , labels = []
    }
