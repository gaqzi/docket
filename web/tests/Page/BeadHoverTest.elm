module Page.BeadHoverTest exposing (suite)

import Connection.Requests as Requests
import Expect
import Fixtures exposing (card, emptyBoard, emptySession)
import Json.Decode as Decode
import Kit.RichText as RichText
import Kit.RichView as RichView
import Main
import Page.BeadTitles as BeadTitles
import Page.Modals as Modals
import Page.Page as Page
import State.Snapshot as Snapshot
import State.Snapshot.Bead exposing (Bead)
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText, style)
import TestPage exposing (flags, update, viewing)
import TestQuery exposing (dataPiece, dataState)
import Threads.Threads as Threads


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
            \_ -> viewing withBoard |> Query.hasNot [ dataPiece "bead-title" ]
        , test "while the title is on its way no box shows" <|
            \_ ->
                hovered
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        , test "the box shows the kept title in the title state once it arrives, with the pointer on the link" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.find [ dataPiece "bead-title" ]
                    |> Query.has [ dataState "title", exactText "Ship the cart" ]
        , test "the box is placed at the anchor" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.find [ class_ "bead-title-place" ]
                    |> Query.has [ style "top" "236px" ]
        , test "the box is drawn outside the card, so the card cannot clip it" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Expect.all
                        [ Query.find [ cardId "c1" ] >> Query.hasNot [ dataPiece "bead-title" ]
                        , Query.findAll [ dataPiece "bead-title" ] >> Query.count (Expect.equal 1)
                        ]
        , test "a kept title shows again on the next hover" <|
            \_ ->
                titled
                    |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> viewing
                    |> Query.find [ dataPiece "bead-title" ]
                    |> Query.has [ dataState "title", exactText "Ship the cart" ]
        , test "hovering another link shows only that link's title" <|
            \_ ->
                titled
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "bl-3.1" "/work/shop" anchor))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        ]


asking : Test
asking =
    describe "asking the server"
        [ test "the first hover asks for the bead with the page id and the project" <|
            \_ ->
                Main.requestsFor withBoard (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> Expect.equal [ Requests.beadRequest "page-1" "sh-12" "/work/shop" ]
        , test "a hover on a title already read asks nothing" <|
            \_ ->
                Main.requestsFor (update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded) titled) (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> Expect.equal []
        , test "a hover while the request is on its way asks nothing" <|
            \_ ->
                Main.requestsFor (update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded) hovered) (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> Expect.equal []
        , test "the box shows when the first answer arrives if the pointer came back to the link meanwhile" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.find [ dataPiece "bead-title" ]
                    |> Query.has [ exactText "Ship the cart" ]
        , test "hovering another bead asks for that bead too" <|
            \_ ->
                Main.requestsFor hovered (Page.BeadTitlesMsg (BeadTitles.BeadHovered "bl-3.1" "/work/shop" anchor))
                    |> Expect.equal [ Requests.beadRequest "page-1" "bl-3.1" "/work/shop" ]
        , test "the answer to the lookup is a message that sends nothing" <|
            \_ ->
                Main.requestsFor hovered (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> Expect.equal []
        , test "leaving sends nothing" <|
            \_ ->
                Main.requestsFor hovered (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> Expect.equal []
        ]


lateAnswers : Test
lateAnswers =
    describe "a title that arrives after the pointer left"
        [ test "shows no box" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        , test "is kept, so the next hover shows it and asks nothing" <|
            \_ ->
                let
                    after : Page.Model
                    after =
                        hovered
                            |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                            |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                in
                Expect.all
                    [ \m -> Main.requestsFor m (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor)) |> Expect.equal []
                    , \m ->
                        update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor)) m
                            |> viewing
                            |> Query.find [ dataPiece "bead-title" ]
                            |> Query.has [ exactText "Ship the cart" ]
                    ]
                    after
        , test "for a bead other than the one pointed at shows no box" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "bl-3.1" "/work/shop" anchor))
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        , test "an answer whose bead has another id keeps no title" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok { shopBead | id = "sh-13", title = "Other" })))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        ]


failing : Test
failing =
    describe "a failed lookup"
        [ test "shows the error text in the error state" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Err "sh-12 was not found in /work/shop")))
                    |> viewing
                    |> Query.find [ dataPiece "bead-title" ]
                    |> Query.has [ dataState "error", exactText "sh-12 was not found in /work/shop" ]
        , test "is asked again on the next hover" <|
            \_ ->
                let
                    after : Page.Model
                    after =
                        hovered
                            |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Err "too many beads are being read, try again")))
                            |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                in
                Main.requestsFor after (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> Expect.equal [ Requests.beadRequest "page-1" "sh-12" "/work/shop" ]
        , test "that arrives after the pointer left shows no box" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Err "nope")))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        , test "for a bead other than the one pointed at shows no box" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "bl-3.1" "/work/shop" anchor))
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Err "nope")))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        , test "shows no error box on the next hover until it fails again" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Err "nope")))
                    |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        ]


leaving : Test
leaving =
    describe "moving the pointer off the link"
        [ test "hides a shown title" <|
            \_ ->
                titled
                    |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        , test "hides an error" <|
            \_ ->
                hovered
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Err "nope")))
                    |> update (Page.BeadTitlesMsg BeadTitles.BeadHoverEnded)
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-title" ]
        ]


untouched : Test
untouched =
    describe "a hover leaves the rest of the page alone"
        [ test "it opens no bead panel" <|
            \_ ->
                titled
                    |> viewing
                    |> Query.hasNot [ dataPiece "bead-panel" ]
        , test "it keeps the open bead panel as it was" <|
            \_ ->
                withBoard
                    |> update (Page.ModalsMsg (Modals.BeadOpened "bl-3.1" "/work/shop"))
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> viewing
                    |> Query.find [ dataPiece "bead-panel" ]
                    |> Query.has [ dataState "loading" ]
        , test "it leaves the card focus as it was" <|
            \_ ->
                withBoard
                    |> update (Page.ThreadsMsg (Threads.CardFocused "c1"))
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor))
                    |> update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead)))
                    |> focusOf
                    |> Expect.equal (Just "c1")
        , test "it adds the title and the hovered link to the model's encoding" <|
            \_ ->
                titled
                    |> Page.encodeModel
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


encodedPairs : Page.Model -> Result Decode.Error (List ( String, Decode.Value ))
encodedPairs model =
    Decode.decodeValue (Decode.keyValuePairs Decode.value) (Page.encodeModel model)


anchor : RichView.Anchor
anchor =
    { left = 110, bottom = 236 }


hovered : Page.Model
hovered =
    update (Page.BeadTitlesMsg (BeadTitles.BeadHovered "sh-12" "/work/shop" anchor)) withBoard


titled : Page.Model
titled =
    update (Page.BeadTitlesMsg (BeadTitles.BeadTitled "sh-12" (Ok shopBead))) hovered


linking : Snapshot.Snapshot
linking =
    { emptyBoard
        | prefixes = [ "bl", "sh" ]
        , sessions =
            [ { emptySession
                | project = "/work/shop"
                , cards =
                    [ { card
                        | id = "c1"
                        , briefing = "the cart, see sh-7"
                        , briefingDoc = RichText.fromText "the cart, see sh-7"
                        , question = "Does sh-12 need the flag from bl-3.1, or does x-12 cover it?"
                      }
                    ]
              }
            ]
    }


withBoard : Page.Model
withBoard =
    update (TestPage.boardLoaded linking) (Main.init { flags | page = "page-1" } |> Tuple.first)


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


focusOf : Page.Model -> Maybe String
focusOf m =
    Page.encodeModel m
        |> Decode.decodeValue (Decode.field "focused" (Decode.nullable Decode.string))
        |> Result.withDefault (Just "undecodable")


cardId : String -> Test.Html.Selector.Selector
cardId name =
    Test.Html.Selector.id ("card-" ++ name)


class_ : String -> Test.Html.Selector.Selector
class_ =
    Test.Html.Selector.class
