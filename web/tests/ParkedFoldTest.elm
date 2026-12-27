module ParkedFoldTest exposing (suite)

{-| A parked card folds to one line until the owner comes back to it. The press
that keeps it open while the mouse is down is ParkedHeldTest.elm.
-}

import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Main
import Piece exposing (Answer(..), Place(..))
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, exactText, id, tag, text)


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
                piece Parked NoPlace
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
                    |> Query.find [ part "question" ]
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
                            piece Parked place
                                |> Expect.all
                                    [ Query.has [ id "card-c5", dataState "parked" ]
                                    , Query.find [ part "question" ] >> Query.has [ class "question-parked", text "Include the benchmark chart, or link to the gist?" ]
                                    , Query.find [ part "tag" ] >> Query.has [ exactText "parked" ]
                                    ]
                    , test (name ++ ": it says how to answer it, for a mouse and for touch") <|
                        \_ ->
                            piece Parked place |> saysSetAside
                    , test (name ++ ": it shows nothing to read or answer with") <|
                        \_ ->
                            piece Parked place |> showsNoBody
                    , test (name ++ ": a click on it focuses it") <|
                        \_ ->
                            piece Parked place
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
                            piece Parked place |> showsBody
                    , test (name ++ ": it has neither Set aside line") <|
                        \_ ->
                            piece Parked place |> saysNothingSetAside
                    , test (name ++ ": the card itself takes no click") <|
                        \_ ->
                            piece Parked place |> takesNoClick
                    ]
                )
                [ ( "focused", Focused ), ( "typed in", Typing "maybe" ) ]
            )
        , describe "is the only kind of card that folds"
            [ test "an open card with no place shows in full" <|
                \_ ->
                    piece Open NoPlace
                        |> Expect.all [ showsBody, saysNothingSetAside ]
            , test "an open card takes no click itself" <|
                \_ ->
                    piece Open NoPlace |> takesNoClick
            , test "a picked card with no place does not fold" <|
                \_ ->
                    piece (Picked "gist") NoPlace
                        |> Expect.all [ offersChartAndGist, saysNothingSetAside ]
            , test "a typed card with no place does not fold" <|
                \_ ->
                    piece (Typed "both") NoPlace
                        |> Expect.all [ offersChartAndGist, saysNothingSetAside ]
            ]
        ]


mockupBoard : Test
mockupBoard =
    describe "on the mockup board"
        [ test "with c2 focused, c5 is folded to its question, tag and Set aside lines" <|
            \_ ->
                cardAfter "c5" [ Main.CardFocused "c2" ]
                    |> Expect.all
                        [ Query.find [ part "question" ] >> Query.has [ class "question-parked", text "Include the benchmark chart, or link to the gist?" ]
                        , Query.find [ part "tag" ] >> Query.has [ exactText "parked" ]
                        , saysSetAside
                        , showsNoBody
                        ]
        , test "before any card is focused, c5 is folded" <|
            \_ ->
                cardAfter "c5" [] |> Expect.all [ saysSetAside, showsNoBody ]
        , test "with c5 focused, it shows its options chart (suggested) and gist" <|
            \_ ->
                cardAfter "c5" [ Main.CardFocused "c5" ]
                    |> Expect.all [ offersChartAndGist, saysNothingSetAside ]
        , test "with c5 focused and t pressed, it shows its options and its answer field" <|
            \_ ->
                cardAfter "c5" [ Main.CardFocused "c5", Main.TypeKeyed "c5" ]
                    |> Expect.all
                        [ Query.has [ attribute (Html.Attributes.attribute "data-place" "typing") ]
                        , offersChartAndGist
                        , Query.has [ tag "textarea" ]
                        , saysNothingSetAside
                        ]
        , test "a click on the folded c5 sends CardFocused for it" <|
            \_ ->
                cardAfter "c5" [ Main.CardFocused "c2" ]
                    |> Event.simulate Event.click
                    |> Event.expect (Main.CardFocused "c5")
        , test "the focus that click sends opens c5" <|
            \_ ->
                cardAfter "c5" [ Main.CardFocused "c2", Main.CardFocused "c5" ]
                    |> offersChartAndGist
        , test "c5 folds again once the focus leaves it" <|
            \_ ->
                cardAfter "c5" [ Main.CardFocused "c5", Main.CardFocused "c4" ]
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
        , Query.hasNot [ part "suggestion" ]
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
        , Query.find [ part "suggestion" ] >> Query.has [ text "Suggested: " ]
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


{-| c5 of the mockup board, with a why that runs past its first paragraph, a
detail of its own and a detail of the chart option, so that folding has all of
them to hide.
-}
parkedCard : Board.Card
parkedCard =
    let
        base : Board.Card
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
            [ { title = "Numbers", body = "Ten runs.", bodyDoc = RichText.fromText "Ten runs.", option = Nothing }
            , { title = "The chart", body = "A bar chart.", bodyDoc = RichText.fromText "A bar chart.", option = Just "chart" }
            ]
        , status = Board.Later
    }


piece : Answer -> Place -> Query.Single Msg
piece =
    pieceOf parkedCard


pieceOf : Board.Card -> Answer -> Place -> Query.Single Msg
pieceOf card answer place =
    Piece.card
        { position = 2
        , card = card
        , answer = answer
        , place = place
        , details = \_ -> False
        , optionDetails = Just "chart"
        , onPick = \_ -> Other
        , onPark = Other
        , onType = \_ -> Other
        , onUse = Other
        , onEnter = Other
        , onToggle = \_ _ -> Other
        , onFocus = Focused_
        , onChip = Focused_
        , onFieldFocus = Other
        , onFieldBlur = Other
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = Other }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = ""
        , prefixes = []
        , onBead = \_ -> Other
        , onBeadHover = \_ _ -> Other
        , onBeadLeave = Other
        , project = "/home/ba/workspace/blog"
        , onFile = \_ _ -> Other
        }
        |> Query.fromHtml


sessions : List Board.Session
sessions =
    let
        base : Board.Card
        base =
            Fixtures.card

        invoice : Board.Card
        invoice =
            { base | source = "shop-42" }

        orm : Board.Card
        orm =
            { base | source = "Draft: Why I stopped using an ORM" }
    in
    [ { session = "invoice-flow"
      , project = "/home/ba/workspace/shop"
      , cards =
            [ { invoice | id = "c1", status = Board.Answered, answer = "Round each line" }
            , { invoice | id = "c2" }
            , { invoice | id = "c3" }
            ]
      , waiting = Nothing
      , firstPrompt = Nothing
      , landing = False
      , landNote = Nothing
      , closable = False
      , removed = False
      , ended = False
      , replacedBy = Nothing
      , idleSince = Nothing
      , name = Nothing
      , lastPrompt = Nothing
      , lastMessageDoc = []
      , scheduledFor = Nothing
      , messages = []
      }
    , { session = "orm-post"
      , project = "/home/ba/workspace/blog"
      , cards =
            [ { orm | id = "c4", status = Board.Answered, answer = "Five years of hand-written SQL" }
            , { parkedCard | source = orm.source }
            ]
      , waiting = Nothing
      , firstPrompt = Nothing
      , landing = False
      , landNote = Nothing
      , closable = False
      , removed = False
      , ended = False
      , replacedBy = Nothing
      , idleSince = Nothing
      , name = Nothing
      , lastPrompt = Nothing
      , lastMessageDoc = []
      , scheduledFor = Nothing
      , messages = []
      }
    ]


{-| The card on the mockup board after the messages that follow its load.
-}
cardAfter : String -> List Main.Msg -> Query.Single Main.Msg
cardAfter card msgs =
    (Main.BoardLoaded Nothing (Ok { notifications = Nothing, reports = [], schedulerOn = False, schedulerRuns = [], feed = [], undo = Nothing, seq = 1, home = "/home/ba", running = [], prefixes = [ "shop" ], units = [], sessions = sessions }) :: msgs)
        |> List.foldl (\msg model -> Main.update msg model |> Tuple.first) Fixtures.fresh
        |> Main.view
        |> Query.fromHtml
        |> Query.find [ id ("card-" ++ card) ]


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


dataState : String -> Selector
dataState name =
    attribute (Html.Attributes.attribute "data-state" name)
