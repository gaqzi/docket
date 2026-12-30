module Threads.FollowUpTest exposing (suite)

{-| A follow-up under the thread it continues while both are in the stack:
where it stands, its indent and the source lines around it.
-}

import Expect
import Fixtures exposing (emptyBoard, emptySession)
import Json.Decode as Decode
import Kit.RichText as RichText
import Page.Page as Page
import State.Snapshot as Snapshot exposing (Status(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (class, containing, exactText, tag, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataPiece)


suite : Test
suite =
    describe "a follow-up"
        [ standing
        , arriving
        , underTopics
        , saved
        ]


standing : Test
standing =
    describe "while the thread it continues is in the stack"
        [ describe "as the page opens"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.cards
                                |> stackShows row.want
                )
                [ { name = "stands under it, indented, and no line of their source is repeated"
                  , cards = background
                  , want = [ headed (Briefed "build") (top "c1"), sub "c3", top "c2" ]
                  }
                , { name = "of another source keeps its own line and briefing, and the line of the source after it is repeated with its first line only"
                  , cards = [ build "c1", build "c2", following "c1" (review "c3") ]
                  , want =
                        [ headed (Briefed "build") (top "c1")
                        , headed (Briefed "review") (sub "c3")
                        , headed (Repeated "build") (top "c2")
                        ]
                  }
                , { name = "of the source of the thread its own thread continues, after one of another source, has its source's name and the first line of its briefing"
                  , cards = [ build "c1", following "c1" (review "c3"), following "c3" (build "c4") ]
                  , want =
                        [ headed (Briefed "build") (top "c1")
                        , headed (Briefed "review") (sub "c3")
                        , headed (Repeated "build") (sub "c4")
                        ]
                  }
                , { name = "of a source that has a follow-up further up under the same thread, after one of another source, has its source's name and the first line of its briefing"
                  , cards = [ build "c1", following "c1" (review "c3"), following "c1" (build "c4"), following "c1" (review "c5") ]
                  , want =
                        [ headed (Briefed "build") (top "c1")
                        , headed (Briefed "review") (sub "c3")
                        , headed (Repeated "build") (sub "c4")
                        , headed (Repeated "review") (sub "c5")
                        ]
                  }
                , { name = "stands with the other follow-ups of its thread in the order they came"
                  , cards = [ build "c1", build "c2", following "c1" (build "c3"), following "c1" (build "c4") ]
                  , want = [ headed (Briefed "build") (top "c1"), sub "c3", sub "c4", top "c2" ]
                  }
                ]
            )
        , describe "once a thread is sent from the open page"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.cards
                                |> apply (List.indexedMap (\index cards -> TestPage.boardChanged (snapshotOf (index + 2) cards)) row.changes)
                                |> stackShows row.want
                )
                [ { name = "loses its indent once that thread is sent, and the source's line stands above it alone"
                  , cards = background
                  , changes = [ sent "c1" background ]
                  , want = [ headed (Briefed "build") (top "c3"), top "c2" ]
                  }
                , { name = "heads its own follow-up of another source once its thread is sent, and the line of its source after them is repeated with its first line only"
                  , cards = leading
                  , changes = [ sent "c1" leading ]
                  , want =
                        [ headed (Briefed "build") (top "c3")
                        , headed (Briefed "review") (sub "c4")
                        , headed (Repeated "build") (top "c2")
                        ]
                  }
                , { name = "of another source takes the line repeated after it along once it is sent itself"
                  , cards = [ build "c1", build "c2", following "c1" (review "c3") ]
                  , changes = [ sent "c3" [ build "c1", build "c2", following "c1" (review "c3") ] ]
                  , want = [ headed (Briefed "build") (top "c1"), top "c2" ]
                  }
                , { name = "is no follow-up: a thread that arrived last keeps its whole line once the thread of another source before it is sent"
                  , cards = [ build "c1", review "c2" ]
                  , changes = [ [ build "c1", review "c2", build "c5" ], sent "c2" [ build "c1", review "c2", build "c5" ] ]
                  , want = [ headed (Briefed "build") (top "c1"), headed (Briefed "build") (top "c5") ]
                  }
                ]
            )
        , describe "a follow-up of a follow-up"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened chain
                                |> changed 2 row.cards
                                |> stackShows row.want
                )
                [ { name = "stands under it at the same indent"
                  , cards = chain
                  , want = [ headed (Briefed "build") (top "c1"), sub "c3", sub "c4", top "c2" ]
                  }
                , { name = "has no indent once the follow-up it continues is sent"
                  , cards = sent "c3" chain
                  , want = [ headed (Briefed "build") (top "c1"), top "c4", top "c2" ]
                  }
                , { name = "keeps its indent once the first thread of the three is sent, and the one between loses its"
                  , cards = sent "c1" chain
                  , want = [ headed (Briefed "build") (top "c3"), sub "c4", top "c2" ]
                  }
                ]
            )
        , describe "a bead's title in the card of a thread after a follow-up"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.cards
                                |> thirdQuestion
                                |> row.check
                )
                [ { name = "is kept in a card under a source's repeated first line, after a follow-up of the same source whose briefing alone says it"
                  , cards = [ build "c1", asking repeated (build "c2"), saying (following "c1" (build "c3")) ]
                  , check = Query.has [ text "(Fix the fonts)" ]
                  }
                , { name = "is left out of a card under a source's repeated first line, when the source's briefing drawn above says it"
                  , cards = [ saying (build "c1"), saying (asking repeated (build "c2")), following "c1" (review "c3") ]
                  , check = Query.hasNot [ text "(Fix the fonts)" ]
                  }
                , { name = "is left out under its topic's briefing, after a follow-up of the same source on another topic with a briefing of its own"
                  , cards =
                        [ about "the cart" (saying (build "c1"))
                        , about "the cart" (saying (asking repeated (build "c2")))
                        , about "the till" (following "c1" (build "c3"))
                        ]
                  , check = Query.hasNot [ text "(Fix the fonts)" ]
                  }
                ]
            )
        ]


repeated : String
repeated =
    "Is dk-1 (Fix the fonts) done?"


saying : Snapshot.Card -> Snapshot.Card
saying card =
    { card | briefing = "dk-1 (Fix the fonts) is next.", briefingDoc = RichText.fromText "dk-1 (Fix the fonts) is next." }


asking : String -> Snapshot.Card -> Snapshot.Card
asking question card =
    { card | question = question }


{-| The question of the third card of the stack.
-}
thirdQuestion : Page.Model -> Query.Single Page.Msg
thirdQuestion model =
    viewing model
        |> Query.find [ dataPiece "stack" ]
        |> Query.findAll [ dataPiece "card" ]
        |> Query.index 2
        |> Query.find [ dataPart "question" ]


arriving : Test
arriving =
    describe "that arrives while the page is open"
        (List.map
            (\( name, thread ) ->
                test name <|
                    \_ ->
                        let
                            cards : List Snapshot.Card
                            cards =
                                [ build "c1", build "c2", following thread (build "c3") ]
                        in
                        opened [ build "c1", build "c2" ]
                            |> changed 2 cards
                            |> changed 3 cards
                            |> stackShows [ headed (Briefed "build") (top "c1"), top "c2", top "c3" ]
            )
            [ ( "goes last without an indent, and stays there", "c1" )
            , ( "has no indent though the thread it continues is the last one", "c2" )
            ]
            ++ List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            Expect.all
                                [ \_ -> opened row.before |> changed 2 row.after |> stackShows row.onThePage
                                , \_ -> opened row.after |> stackShows row.reloaded
                                ]
                                ()
                )
                [ { name = "has no indent when the follow-up it continues arrives with it, and both are indented after a reload"
                  , before = [ build "c1", build "c2" ]
                  , after = [ build "c1", build "c2", following "c1" (build "c3"), following "c3" (build "c4") ]
                  , onThePage = [ headed (Briefed "build") (top "c1"), top "c2", top "c3", top "c4" ]
                  , reloaded = [ headed (Briefed "build") (top "c1"), sub "c3", sub "c4", top "c2" ]
                  }
                , { name = "goes last without an indent when the thread it continues arrives with it, and stands under it after a reload"
                  , before = [ build "c1" ]
                  , after = [ build "c1", build "c5", build "c6", following "c5" (build "c7") ]
                  , onThePage = [ headed (Briefed "build") (top "c1"), top "c5", top "c6", top "c7" ]
                  , reloaded = [ headed (Briefed "build") (top "c1"), top "c5", sub "c7", top "c6" ]
                  }
                ]
            ++ List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            TestPage.fresh
                                |> apply [ TestPage.boardLoaded row.before, TestPage.boardChanged row.after ]
                                |> stacksShow row.want
                )
                [ { name = "has no indent when it arrives with its thread on a page whose first board is the one the page starts with"
                  , before = { emptyBoard | seq = 0 }
                  , after = snapshotOf 1 [ build "c1", following "c1" (build "c2") ]
                  , want = [ [ headed (Briefed "build") (top "c1"), top "c2" ] ]
                  }
                , { name = "has no indent when it arrives with its thread on a page opened with no threads"
                  , before = snapshotOf 1 []
                  , after = snapshotOf 2 [ build "c1", following "c1" (build "c2") ]
                  , want = [ [ headed (Briefed "build") (top "c1"), top "c2" ] ]
                  }
                , { name = "has no indent when it arrives with its thread from a session new to the page"
                  , before = snapshotOf 1 [ review "c5" ]
                  , after =
                        { emptyBoard
                            | seq = 2
                            , prefixes = [ "dk" ]
                            , sessions =
                                [ { emptySession | cards = [ review "c5" ] }
                                , { emptySession | session = "s2", cards = [ build "c1", following "c1" (build "c2") ] }
                                ]
                        }
                  , want = [ [ headed (Briefed "review") (top "c5") ], [ headed (Briefed "build") (top "c1"), top "c2" ] ]
                  }
                ]
            ++ [ test "stands under its thread after a reload, also under the last one" <|
                    \_ ->
                        opened [ build "c1", build "c2", following "c2" (build "c3") ]
                            |> stackShows [ headed (Briefed "build") (top "c1"), top "c2", sub "c3" ]
               , test "is followed by a new thread of its source that stands outside it, under a line of its own" <|
                    \_ ->
                        let
                            first : List Snapshot.Card
                            first =
                                [ build "c1", following "c1" (review "c3") ]
                        in
                        opened first
                            |> changed 2 (first ++ [ review "c5" ])
                            |> stackShows
                                [ headed (Briefed "build") (top "c1")
                                , headed (Briefed "review") (sub "c3")
                                , headed (Headed "review") (top "c5")
                                ]
               ]
        )


underTopics : Test
underTopics =
    describe "and topics"
        ((test "of another topic than its thread has its source's line and briefing, and the line is not repeated after it" <|
            \_ ->
                opened
                    [ about "the cart" (build "c1")
                    , about "the cart" (build "c2")
                    , about "the till" (following "c1" (build "c3"))
                    ]
                    |> stackShows
                        [ headed (Briefed "build") (top "c1")
                        , headed (Briefed "build") (sub "c3")
                        , top "c2"
                        ]
         )
            :: List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened
                                [ about row.thread (build "c1")
                                , about row.thread (build "c2")
                                , about row.followUp (following "c1" (review "c3"))
                                ]
                                |> Expect.all
                                    [ stackShows
                                        [ headed (Briefed "build") (top "c1")
                                        , headed (Briefed "review") (sub "c3")
                                        , headed (Repeated "build") (top "c2")
                                        ]
                                    , viewing >> Query.findAll [ dataPart "topic" ] >> Query.count (Expect.equal row.headings)
                                    , viewing >> Query.findAll [ dataPart "source", class "under-topic" ] >> Query.count (Expect.equal row.underTopic)
                                    ]
                )
                [ { name = "under a topic's heading stands there indented as a follow-up too", thread = "the cart", followUp = "the cart", headings = 1, underTopic = 3 }
                , { name = "of another topic stands under its thread, with no heading of its own topic and no heading repeated after it", thread = "the cart", followUp = "the till", headings = 1, underTopic = 3 }
                , { name = "with a topic its thread has not stands under it with no heading", thread = "", followUp = "the till", headings = 0, underTopic = 0 }
                ]
            ++ List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            let
                                cards : List Snapshot.Card
                                cards =
                                    [ about row.topic (build "c0")
                                    , about row.topic (build "c1")
                                    , about row.topic (build "c2")
                                    , about "the till" (following "c1" (build "c3"))
                                    ]
                            in
                            opened cards
                                |> changed 2 (sent "c1" cards)
                                |> stackShows
                                    [ headed (Briefed "build") (top "c0")
                                    , headed (Briefed "build") (top "c3")
                                    , headed (Repeated "build") (top "c2")
                                    ]
                )
                [ { name = "of another topic, once its thread is sent, is followed by its source's repeated first line over the next thread of the first topic", topic = "the cart" }
                , { name = "with a topic its thread has not, once that thread is sent, is followed by its source's repeated first line over the next thread with no topic", topic = "" }
                ]
        )


saved : Test
saved =
    describe "a saved page"
        [ test "opens with the same indents, one that arrived last still without" <|
            \_ ->
                opened background
                    |> changed 2 (background ++ [ following "c2" (build "c4") ])
                    |> reopenedShows [ headed (Briefed "build") (top "c1"), sub "c3", top "c2", top "c4" ]
        , test "whose order puts no group under a thread, as one saved before there were any, opens with every card, a follow-up too" <|
            \_ ->
                -- the follow-up arrives after its thread, so the saved order has no "follows"
                opened [ build "c1", build "c2" ]
                    |> changed 2 background
                    |> reopenedShows [ headed (Briefed "build") (top "c1"), top "c2", top "c3" ]
        ]


reopenedShows : List Seen -> Page.Model -> Expect.Expectation
reopenedShows want model =
    case Decode.decodeValue Page.modelDecoder (Page.encodeModel model) of
        Ok reopened ->
            stackShows want reopened

        Err error ->
            Expect.fail (Decode.errorToString error)


background : List Snapshot.Card
background =
    [ build "c1", build "c2", following "c1" (build "c3") ]


chain : List Snapshot.Card
chain =
    background ++ [ following "c3" (build "c4") ]


leading : List Snapshot.Card
leading =
    [ build "c1", build "c2", following "c1" (build "c3"), following "c3" (review "c4") ]


{-| A card of the source, asking its own id, so that it is told apart on the page.
-}
cardOf : String -> String -> Snapshot.Card
cardOf source id =
    let
        card : Snapshot.Card
        card =
            Fixtures.card

        briefing : String
        briefing =
            source ++ "'s plan.\nIts rest."
    in
    { card | id = id, question = id, source = source, briefing = briefing, briefingDoc = RichText.fromText briefing }


build : String -> Snapshot.Card
build =
    cardOf "build"


review : String -> Snapshot.Card
review =
    cardOf "review"


following : String -> Snapshot.Card -> Snapshot.Card
following thread card =
    { card | follows = Just { card = thread, question = thread, answer = "" } }


about : String -> Snapshot.Card -> Snapshot.Card
about topic card =
    { card | topic = topic }


sent : String -> List Snapshot.Card -> List Snapshot.Card
sent id =
    List.map
        (\card ->
            if card.id == id then
                { card | status = Sent, answer = "8080" }

            else
                card
        )


snapshotOf : Int -> List Snapshot.Card -> Snapshot.Snapshot
snapshotOf seq cards =
    { emptyBoard | seq = seq, prefixes = [ "dk" ], sessions = [ { emptySession | cards = cards } ] }


opened : List Snapshot.Card -> Page.Model
opened cards =
    TestPage.fresh |> apply [ TestPage.boardLoaded (snapshotOf 1 cards) ]


changed : Int -> List Snapshot.Card -> Page.Model -> Page.Model
changed seq cards =
    apply [ TestPage.boardChanged (snapshotOf seq cards) ]


{-| A source line: with the first line of its briefing, with that line repeated,
where nothing folds, or with its name whatever else it holds.
-}
type Line
    = Briefed String
    | Repeated String
    | Headed String


{-| A thread in the stack, by its id: whether it is indented as a follow-up, and
the source line directly above it.
-}
type alias Seen =
    { id : String
    , indented : Bool
    , line : Maybe Line
    }


top : String -> Seen
top id =
    { id = id, indented = False, line = Nothing }


sub : String -> Seen
sub id =
    { id = id, indented = True, line = Nothing }


headed : Line -> Seen -> Seen
headed line seen =
    { seen | line = Just line }


{-| The stack draws these threads in this order, indents these alone, and has
these source lines and no other.
-}
stackShows : List Seen -> Page.Model -> Expect.Expectation
stackShows want =
    viewing >> Query.find [ dataPiece "stack" ] >> shows want


{-| As stackShows, for each stack of the page in turn.
-}
stacksShow : List (List Seen) -> Page.Model -> Expect.Expectation
stacksShow want =
    viewing >> Query.findAll [ dataPiece "stack" ] >> each (List.map shows want)


shows : List Seen -> Query.Single Page.Msg -> Expect.Expectation
shows want =
    let
        indented : List String
        indented =
            want |> List.filter .indented |> List.map .id

        lines : List ( String, Line )
        lines =
            List.filterMap (\seen -> Maybe.map (Tuple.pair seen.id) seen.line) want
    in
    Expect.all
        [ Query.findAll [ dataPiece "card" ] >> each (List.map (\seen -> asks seen.id) want)
        , Query.findAll [ dataPart "source", class "follow-up" ]
            >> each (List.map (\id -> Query.findAll [ dataPiece "card" ] >> each [ asks id ]) indented)
        , Query.findAll [ dataPart "source-line" ] >> Query.count (Expect.equal (List.length lines))
        , Query.findAll [ dataPart "source", containing [ dataPart "source-line" ] ]
            >> each (List.map (\( id, line ) -> lineAbove id line) lines)
        ]


each : List (Query.Single msg -> Expect.Expectation) -> Query.Multiple msg -> Expect.Expectation
each want =
    Expect.all
        (Query.count (Expect.equal (List.length want))
            :: List.indexedMap (\index one -> Query.index index >> one) want
        )


asks : String -> Query.Single msg -> Expect.Expectation
asks id =
    Query.find [ dataPart "question" ] >> Query.has [ exactText id ]


{-| A source's element whose first card is this one, under this line.
-}
lineAbove : String -> Line -> Query.Single msg -> Expect.Expectation
lineAbove id line =
    let
        named : String -> Query.Single msg -> Expect.Expectation
        named name =
            Query.find [ dataPart "source-name" ] >> Query.has [ exactText name ]

        first : Query.Single msg -> Expect.Expectation
        first =
            Query.findAll [ dataPiece "card" ] >> Query.index 0 >> asks id
    in
    case line of
        Briefed name ->
            Expect.all
                [ first
                , named name
                , Query.find [ dataPart "source-line" ] >> Query.find [ dataPart "first-line" ] >> Query.has [ text (name ++ "'s plan.") ]
                ]

        Repeated name ->
            Expect.all
                [ first
                , named name
                , Query.find [ dataPart "source-line" ] >> Query.find [ dataPart "first-line" ] >> Query.has [ text (name ++ "'s plan.") ]
                , Query.findAll [ tag "summary", dataPart "source-line" ] >> Query.count (Expect.equal 0)
                ]

        Headed name ->
            Expect.all [ first, named name ]
