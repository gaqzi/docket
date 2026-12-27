module BeadHoverTest exposing (suite)

import Api
import Bead exposing (Bead)
import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Main
import Piece
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, exactText, style)


suite : Test
suite =
    describe "pointing at a bead link"
        [ showing
        , asking
        , lateAnswers
        , failing
        , leaving
        , untouched
        ]


showing : Test
showing =
    describe "the title box"
        [ test "no box shows before any hover" <|
            \_ -> viewing withBoard |> Query.hasNot [ piece "bead-title" ]
        , test "while the title is on its way no box shows" <|
            \_ ->
                hovered
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        , test "the box shows the kept title in the title state once it arrives, with the pointer on the link" <|
            \_ ->
                hovered
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.find [ piece "bead-title" ]
                    |> Query.has [ state "title", exactText "Ship the cart" ]
        , test "the box is placed at the anchor" <|
            \_ ->
                hovered
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.find [ class_ "bead-title-place" ]
                    |> Query.has [ style "top" "236px" ]
        , test "the box is drawn outside the card, so the card cannot clip it" <|
            \_ ->
                hovered
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> viewing
                    |> Expect.all
                        [ Query.find [ cardId "c1" ] >> Query.hasNot [ piece "bead-title" ]
                        , Query.findAll [ piece "bead-title" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a kept title shows again on the next hover" <|
            \_ ->
                titled
                    |> update Main.BeadHoverEnded
                    |> update (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> viewing
                    |> Query.find [ piece "bead-title" ]
                    |> Query.has [ state "title", exactText "Ship the cart" ]
        , test "hovering another link shows only that link's title" <|
            \_ ->
                titled
                    |> update (Main.BeadHovered "bl-3.1" "/work/shop" anchor)
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        ]


asking : Test
asking =
    describe "asking the server"
        [ test "the first hover asks for the bead with the page id and the project" <|
            \_ ->
                Main.requestsFor withBoard (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> Expect.equal [ Api.beadRequest "page-1" "sh-12" "/work/shop" ]
        , test "a hover on a title already read asks nothing" <|
            \_ ->
                Main.requestsFor (update Main.BeadHoverEnded titled) (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> Expect.equal []
        , test "a hover while the request is on its way asks nothing" <|
            \_ ->
                Main.requestsFor (update Main.BeadHoverEnded hovered) (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> Expect.equal []
        , test "the box shows when the first answer arrives if the pointer came back to the link meanwhile" <|
            \_ ->
                hovered
                    |> update Main.BeadHoverEnded
                    |> update (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.find [ piece "bead-title" ]
                    |> Query.has [ exactText "Ship the cart" ]
        , test "hovering another bead asks for that bead too" <|
            \_ ->
                Main.requestsFor hovered (Main.BeadHovered "bl-3.1" "/work/shop" anchor)
                    |> Expect.equal [ Api.beadRequest "page-1" "bl-3.1" "/work/shop" ]
        , test "the answer to the lookup is a message that sends nothing" <|
            \_ ->
                Main.requestsFor hovered (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> Expect.equal []
        , test "leaving sends nothing" <|
            \_ ->
                Main.requestsFor hovered Main.BeadHoverEnded
                    |> Expect.equal []
        ]


lateAnswers : Test
lateAnswers =
    describe "a title that arrives after the pointer left"
        [ test "shows no box" <|
            \_ ->
                hovered
                    |> update Main.BeadHoverEnded
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        , test "is kept, so the next hover shows it and asks nothing" <|
            \_ ->
                let
                    after : Main.Model
                    after =
                        hovered
                            |> update Main.BeadHoverEnded
                            |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                in
                Expect.all
                    [ \m -> Main.requestsFor m (Main.BeadHovered "sh-12" "/work/shop" anchor) |> Expect.equal []
                    , \m ->
                        update (Main.BeadHovered "sh-12" "/work/shop" anchor) m
                            |> viewing
                            |> Query.find [ piece "bead-title" ]
                            |> Query.has [ exactText "Ship the cart" ]
                    ]
                    after
        , test "for a bead other than the one pointed at shows no box" <|
            \_ ->
                hovered
                    |> update (Main.BeadHovered "bl-3.1" "/work/shop" anchor)
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        , test "an answer whose bead has another id keeps no title" <|
            \_ ->
                hovered
                    |> update (Main.BeadTitled "sh-12" (Ok { shopBead | id = "sh-13", title = "Other" }))
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        ]


failing : Test
failing =
    describe "a failed lookup"
        [ test "shows the error text in the error state" <|
            \_ ->
                hovered
                    |> update (Main.BeadTitled "sh-12" (Err "sh-12 was not found in /work/shop"))
                    |> viewing
                    |> Query.find [ piece "bead-title" ]
                    |> Query.has [ state "error", exactText "sh-12 was not found in /work/shop" ]
        , test "is asked again on the next hover" <|
            \_ ->
                let
                    after : Main.Model
                    after =
                        hovered
                            |> update (Main.BeadTitled "sh-12" (Err "too many beads are being read, try again"))
                            |> update Main.BeadHoverEnded
                in
                Main.requestsFor after (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> Expect.equal [ Api.beadRequest "page-1" "sh-12" "/work/shop" ]
        , test "that arrives after the pointer left shows no box" <|
            \_ ->
                hovered
                    |> update Main.BeadHoverEnded
                    |> update (Main.BeadTitled "sh-12" (Err "nope"))
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        , test "for a bead other than the one pointed at shows no box" <|
            \_ ->
                hovered
                    |> update (Main.BeadHovered "bl-3.1" "/work/shop" anchor)
                    |> update (Main.BeadTitled "sh-12" (Err "nope"))
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        , test "shows no error box on the next hover until it fails again" <|
            \_ ->
                hovered
                    |> update (Main.BeadTitled "sh-12" (Err "nope"))
                    |> update Main.BeadHoverEnded
                    |> update (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        ]


leaving : Test
leaving =
    describe "moving the pointer off the link"
        [ test "hides a shown title" <|
            \_ ->
                titled
                    |> update Main.BeadHoverEnded
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        , test "hides an error" <|
            \_ ->
                hovered
                    |> update (Main.BeadTitled "sh-12" (Err "nope"))
                    |> update Main.BeadHoverEnded
                    |> viewing
                    |> Query.hasNot [ piece "bead-title" ]
        ]


untouched : Test
untouched =
    describe "a hover leaves the rest of the page alone"
        [ test "it opens no bead panel" <|
            \_ ->
                titled
                    |> viewing
                    |> Query.hasNot [ piece "bead-panel" ]
        , test "it keeps the open bead panel as it was" <|
            \_ ->
                withBoard
                    |> update (Main.BeadOpened "bl-3.1" "/work/shop")
                    |> update (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> viewing
                    |> Query.find [ piece "bead-panel" ]
                    |> Query.has [ state "loading" ]
        , test "it leaves the card focus as it was" <|
            \_ ->
                withBoard
                    |> update (Main.CardFocused "c1")
                    |> update (Main.BeadHovered "sh-12" "/work/shop" anchor)
                    |> update (Main.BeadTitled "sh-12" (Ok shopBead))
                    |> focusOf
                    |> Expect.equal (Just "c1")
        , test "it adds the title and the hovered link to the model's encoding" <|
            \_ ->
                titled
                    |> Main.encodeModel
                    |> Decode.decodeValue
                        (Decode.map2 Tuple.pair
                            (Decode.at [ "beadTitles", "sh-12" ] Decode.string)
                            (Decode.at [ "beadHover", "id" ] Decode.string)
                        )
                    |> Expect.equal (Ok ( "Ship the cart", "sh-12" ))
        , test "it adds nothing else to the model's encoding" <|
            \_ ->
                Expect.equal
                    (encodedPairs withBoard)
                    (encodedPairs titled
                        |> Result.map (List.filter (\( key, _ ) -> key /= "beadTitles" && key /= "beadHover"))
                    )
        ]


encodedPairs : Main.Model -> Result Decode.Error (List ( String, Decode.Value ))
encodedPairs model =
    Decode.decodeValue (Decode.keyValuePairs Decode.value) (Main.encodeModel model)


anchor : Piece.Anchor
anchor =
    { left = 110, bottom = 236 }


hovered : Main.Model
hovered =
    update (Main.BeadHovered "sh-12" "/work/shop" anchor) withBoard


titled : Main.Model
titled =
    update (Main.BeadTitled "sh-12" (Ok shopBead)) hovered


linking : Board.Board
linking =
    { notifications = Nothing
    , reports = []
    , schedulerOn = False
    , schedulerRuns = []
    , feed = []
    , undo = Nothing
    , seq = 1
    , home = ""
    , running = []
    , prefixes = [ "bl", "sh" ]
    , units = []
    , sessions =
        [ { session = "s1"
          , project = "/work/shop"
          , cards =
                [ { card
                    | id = "c1"
                    , briefing = "the cart, see sh-7"
                    , briefingDoc = RichText.fromText "the cart, see sh-7"
                    , question = "Does sh-12 need the flag from bl-3.1, or does x-12 cover it?"
                  }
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
    }


card : Board.Card
card =
    Fixtures.card


withBoard : Main.Model
withBoard =
    update (Main.BoardLoaded Nothing (Ok linking)) Fixtures.fresh


shopBead : Bead
shopBead =
    { id = "sh-12"
    , title = "Ship the cart"
    , status = "open"
    , description = Just "Carts are kept a day."
    , design = Nothing
    , acceptanceCriteria = Nothing
    , notes = Nothing
    , labels = []
    }


update : Main.Msg -> Main.Model -> Main.Model
update msg m =
    Main.update msg m |> Tuple.first


viewing : Main.Model -> Query.Single Main.Msg
viewing m =
    Main.view m |> Query.fromHtml


focusOf : Main.Model -> Maybe String
focusOf m =
    Main.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


cardId : String -> Test.Html.Selector.Selector
cardId name =
    Test.Html.Selector.id ("card-" ++ name)


class_ : String -> Test.Html.Selector.Selector
class_ =
    Test.Html.Selector.class


piece : String -> Test.Html.Selector.Selector
piece name =
    attribute (Html.Attributes.attribute "data-piece" name)


state : String -> Test.Html.Selector.Selector
state name =
    attribute (Html.Attributes.attribute "data-state" name)
