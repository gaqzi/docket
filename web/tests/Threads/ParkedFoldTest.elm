module Threads.ParkedFoldTest exposing (suite)

{-| A parked card folds to one line until the owner comes back to it. The press
that keeps it open while the mouse is down is ParkedHeldTest.elm.
-}

import Expect
import Fixtures exposing (emptyBoard, emptyDetail, emptySession)
import Html.Attributes
import Json.Encode as Encode
import Kit.RichText as RichText
import Kit.RichView as RichView
import Page.Page as Page
import State.Snapshot as Snapshot
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, id, tag, text)
import TestPage exposing (apply, viewing)
import TestQuery exposing (dataPart, dataState)
import Threads.CardView as CardView exposing (Answer(..), Place(..))
import Threads.Threads as Threads
import ViewFixtures


type Msg
    = Focused_
    | Other


suite : Test
suite =
    describe "a parked card"
        [ pieceRules
        , focusable
        , mockupBoard
        ]


focusable : Test
focusable =
    describe "what of a folded card can take focus"
        [ test "nothing when its question holds no link" <|
            \_ ->
                drawnCard Parked NoPlace
                    |> Expect.all
                        [ Query.hasNot [ tag "a" ]
                        , Query.hasNot [ tag "button" ]
                        , Query.hasNot [ tag "input" ]
                        , Query.hasNot [ tag "textarea" ]
                        , Query.hasNot [ attribute (Html.Attributes.attribute "tabindex" "0") ]
                        ]
        , test "the link its question holds" <|
            \_ ->
                linked
                    |> Query.find [ dataPart "question" ]
                    |> Query.has [ tag "a", text "/home/ba/workspace/blog/bench.md" ]
        , test "and focus reaching that link focuses the card" <|
            \_ ->
                linked
                    |> Event.simulate (Event.custom "focusin" (Encode.object []))
                    |> Event.expect Focused_
        ]


linked : Query.Single Msg
linked =
    pieceOf { parkedCard | question = "Link /home/ba/workspace/blog/bench.md?" } Parked NoPlace


pieceRules : Test
pieceRules =
    describe "as a piece"
        [ describe "folds when the owner is not on it"
            (List.concatMap
                (\( name, place ) ->
                    [ test (name ++ ": its question stays, tagged parked") <|
                        \_ ->
                            drawnCard Parked place
                                |> Expect.all
                                    [ Query.has [ id "card-c5", dataState "parked" ]
                                    , Query.find [ dataPart "question" ] >> Query.has [ class "question-parked", text "Include the benchmark chart, or link to the gist?" ]
                                    , Query.find [ dataPart "tag" ] >> Query.has [ exactText "parked" ]
                                    ]
                    , test (name ++ ": it says how to answer it, for a mouse and for touch") <|
                        \_ ->
                            drawnCard Parked place |> saysSetAside
                    , test (name ++ ": it shows nothing to read or answer with") <|
                        \_ ->
                            drawnCard Parked place |> showsNoBody
                    , test (name ++ ": a click on it focuses it") <|
                        \_ ->
                            drawnCard Parked place
                                |> Event.simulate Event.click
                                |> Event.expect Focused_
                    ]
                )
                [ ( "with no place", NoPlace ), ( "as the start here card", StartHere ) ]
            )
        , describe "shows in full while the owner is on it"
            (List.concatMap
                (\( name, place ) ->
                    [ test (name ++ ": it has its options, recommendation, why, details, field and buttons") <|
                        \_ ->
                            drawnCard Parked place |> showsBody
                    , test (name ++ ": it has neither Set aside line") <|
                        \_ ->
                            drawnCard Parked place |> saysNothingSetAside
                    , test (name ++ ": the card itself takes no click") <|
                        \_ ->
                            drawnCard Parked place |> takesNoClick
                    ]
                )
                [ ( "focused", Focused ), ( "typed in", Typing "maybe" ) ]
            )
        , describe "is the only kind of card that folds"
            [ test "an open card with no place shows in full" <|
                \_ ->
                    drawnCard Open NoPlace
                        |> Expect.all [ showsBody, saysNothingSetAside ]
            , test "an open card takes no click itself" <|
                \_ ->
                    drawnCard Open NoPlace |> takesNoClick
            , test "a picked card with no place does not fold" <|
                \_ ->
                    drawnCard (Picked "gist") NoPlace
                        |> Expect.all [ offersChartAndGist, saysNothingSetAside ]
            , test "a typed card with no place does not fold" <|
                \_ ->
                    drawnCard (Typed "both") NoPlace
                        |> Expect.all [ offersChartAndGist, saysNothingSetAside ]
            ]
        ]


mockupBoard : Test
mockupBoard =
    describe "on the mockup board"
        [ test "with c2 focused, c5 is folded to its question, tag and Set aside lines" <|
            \_ ->
                cardAfter "c5" [ Page.ThreadsMsg (Threads.CardFocused "c2") ]
                    |> Expect.all
                        [ Query.find [ dataPart "question" ] >> Query.has [ class "question-parked", text "Include the benchmark chart, or link to the gist?" ]
                        , Query.find [ dataPart "tag" ] >> Query.has [ exactText "parked" ]
                        , saysSetAside
                        , showsNoBody
                        ]
        , test "before any card is focused, c5 is folded" <|
            \_ ->
                cardAfter "c5" [] |> Expect.all [ saysSetAside, showsNoBody ]
        , test "with c5 focused, it shows its options chart (suggested) and gist" <|
            \_ ->
                cardAfter "c5" [ Page.ThreadsMsg (Threads.CardFocused "c5") ]
                    |> Expect.all [ offersChartAndGist, saysNothingSetAside ]
        , test "with c5 focused and t pressed, it shows its options and its answer field" <|
            \_ ->
                cardAfter "c5" [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.TypeKeyed "c5") ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-place" "typing") ]
                        , offersChartAndGist
                        , Query.has [ tag "textarea" ]
                        , saysNothingSetAside
                        ]
        , test "a click on the folded c5 sends CardFocused for it" <|
            \_ ->
                cardAfter "c5" [ Page.ThreadsMsg (Threads.CardFocused "c2") ]
                    |> Event.simulate Event.click
                    |> Event.expect (Page.ThreadsMsg (Threads.CardFocused "c5"))
        , test "the focus that click sends opens c5" <|
            \_ ->
                cardAfter "c5" [ Page.ThreadsMsg (Threads.CardFocused "c2"), Page.ThreadsMsg (Threads.CardFocused "c5") ]
                    |> offersChartAndGist
        , test "c5 folds again once the focus leaves it" <|
            \_ ->
                cardAfter "c5" [ Page.ThreadsMsg (Threads.CardFocused "c5"), Page.ThreadsMsg (Threads.CardFocused "c4") ]
                    |> Expect.all [ saysSetAside, showsNoBody ]
        ]


saysSetAside : Query.Single msg -> Expect.Expectation
saysSetAside =
    Expect.all
        [ Query.find [ class "hint" ] >> Query.has [ exactText "Set aside. Click it to answer or leave it." ]
        , Query.find [ class "hint-touch" ] >> Query.has [ exactText "Set aside. Tap it to answer or leave it." ]
        ]


saysNothingSetAside : Query.Single msg -> Expect.Expectation
saysNothingSetAside =
    Expect.all
        [ Query.hasNot [ text "Set aside" ]
        , Query.hasNot [ class "hint-touch" ]
        ]


showsNoBody : Query.Single msg -> Expect.Expectation
showsNoBody =
    Expect.all
        [ Query.hasNot [ class "options" ]
        , Query.hasNot [ class "option-details" ]
        , Query.hasNot [ dataPart "suggestion" ]
        , Query.hasNot [ class "why" ]
        , Query.hasNot [ text "Readers skip links." ]
        , Query.hasNot [ tag "details" ]
        , Query.hasNot [ tag "textarea" ]
        , Query.hasNot [ tag "button" ]
        ]


showsBody : Query.Single msg -> Expect.Expectation
showsBody =
    Expect.all
        [ Query.find [ class "options" ] >> Query.findAll [ tag "button" ] >> Query.count (Expect.equal 2)
        , Query.find [ dataPart "suggestion" ] >> Query.has [ text "Suggested: " ]
        , Query.has [ text "Readers skip links." ]
        , Query.has [ class "option-details" ]
        , Query.findAll [ tag "details" ] >> Query.count (Expect.equal 2)
        , Query.has [ tag "textarea" ]
        , Query.find [ class "actions" ] >> Query.findAll [ tag "button" ] >> Query.count (Expect.equal 2)
        ]


offersChartAndGist : Query.Single msg -> Expect.Expectation
offersChartAndGist =
    Query.find [ class "options" ]
        >> Query.findAll [ tag "button" ]
        >> Expect.all
            [ Query.count (Expect.equal 2)
            , Query.index 0 >> Query.has [ text "chart (suggested)" ]
            , Query.index 1 >> Query.has [ text "gist" ]
            ]


takesNoClick : Query.Single msg -> Expect.Expectation
takesNoClick shown =
    shown
        |> Event.simulate Event.click
        |> Event.toResult
        |> Expect.err


{-| c5 of the mockup snapshot, with a why that runs past its first paragraph, a
detail of its own and a detail of the chart option, so that folding has all of
them to hide.
-}
parkedCard : Snapshot.Card
parkedCard =
    let
        base : Snapshot.Card
        base =
            Fixtures.card
    in
    { base
        | id = "c5"
        , question = "Include the benchmark chart, or link to the gist?"
        , options = [ "chart", "gist" ]
        , recommendation = "chart"
        , why = "It is seen at once.\n\nReaders skip links."
        , whyDoc = [ RichText.Paragraph [ RichText.Text "It is seen at once." ], RichText.Paragraph [ RichText.Text "Readers skip links." ] ]
        , details =
            [ { emptyDetail | title = "Numbers", body = "Ten runs.", bodyDoc = RichText.fromText "Ten runs.", option = Nothing }
            , { emptyDetail | title = "The chart", body = "A bar chart.", bodyDoc = RichText.fromText "A bar chart.", option = Just "chart" }
            ]
        , status = Snapshot.Later
    }


drawnCard : Answer -> Place -> Query.Single Msg
drawnCard =
    pieceOf parkedCard


pieceOf : Snapshot.Card -> Answer -> Place -> Query.Single Msg
pieceOf card answer place =
    let
        base : CardView.CardConfig Msg
        base =
            ViewFixtures.cardConfig Other

        links : RichView.Links Msg
        links =
            ViewFixtures.links Other
    in
    CardView.card
        { base
            | position = 2
            , card = card
            , answer = answer
            , place = place
            , optionDetails = Just "chart"
            , onFocus = Focused_
            , links =
                { links
                    | project = "/home/ba/workspace/blog"
                }
        }
        |> Query.fromHtml


sessions : List Snapshot.Session
sessions =
    let
        base : Snapshot.Card
        base =
            Fixtures.card

        invoice : Snapshot.Card
        invoice =
            { base | source = "shop-42" }

        orm : Snapshot.Card
        orm =
            { base | source = "Draft: Why I stopped using an ORM" }
    in
    [ { emptySession
        | session = "invoice-flow"
        , project = "/home/ba/workspace/shop"
        , cards =
            [ { invoice | id = "c1", status = Snapshot.Answered, answer = "Round each line" }
            , { invoice | id = "c2" }
            , { invoice | id = "c3" }
            ]
      }
    , { emptySession
        | session = "orm-post"
        , project = "/home/ba/workspace/blog"
        , cards =
            [ { orm | id = "c4", status = Snapshot.Answered, answer = "Five years of hand-written SQL" }
            , { parkedCard | source = orm.source }
            ]
      }
    ]


{-| The card on a page that loaded the mockup snapshot, after the messages that
follow the load.
-}
cardAfter : String -> List Page.Msg -> Query.Single Page.Msg
cardAfter card msgs =
    apply (TestPage.boardLoaded { emptyBoard | home = "/home/ba", prefixes = [ "shop" ], sessions = sessions } :: msgs) TestPage.fresh
        |> viewing
        |> Query.find [ id ("card-" ++ card) ]
