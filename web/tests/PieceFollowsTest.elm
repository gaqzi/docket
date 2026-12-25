module PieceFollowsTest exposing (suite)

{-| A card that follows an earlier ask shows that ask's question and answer
above its own question.
-}

import Board
import Expect
import Fixtures exposing (Child(..), childrenAre)
import Html.Attributes
import Json.Decode as Decode
import Piece exposing (Answer(..), Place(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, exactText)


suite : Test
suite =
    describe "a card that follows an earlier ask"
        [ test "shows the quoted question and its answer ahead of its own question" <|
            \_ ->
                shown Open (following "Which host?" "localhost")
                    |> Query.children []
                    |> Query.index 1
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 0
                            >> Expect.all
                                [ Query.has [ part "follows" ]
                                , Query.hasNot [ part "question" ]
                                , Query.find [ part "follows-question" ] >> Query.has [ exactText "Which host?" ]
                                , Query.find [ part "follows-answer" ] >> Query.has [ exactText "localhost" ]
                                ]
                        , Query.index 1 >> Query.find [ part "question" ] >> Query.has [ exactText "Which port?" ]
                        ]
        , test "shows the question alone while the quoted ask has no answer" <|
            \_ ->
                shown Open (following "Which host?" "")
                    |> Expect.all
                        [ Query.find [ part "follows-question" ] >> Query.has [ exactText "Which host?" ]
                        , Query.hasNot [ part "follows-answer" ]
                        ]
        , test "shows both as one plain text each, whole, with line breaks and nothing linked or marked up" <|
            \_ ->
                let
                    question : String
                    question =
                        "Is **dk-9** done, as https://example.com/a says?\nSee /home/ba/workspace/blog/bench.md and `go test` before you answer, however long this line of the question turns out to be."

                    answer : String
                    answer =
                        "<b>Not yet</b>\ndk-9 waits."
                in
                shown Open (following question answer)
                    |> Expect.all
                        [ Query.find [ part "follows-question" ] >> childrenAre [ Holds (exactText question) ]
                        , Query.find [ part "follows-answer" ] >> childrenAre [ Holds (exactText answer) ]
                        ]
        , test "shows the quote while it is set aside" <|
            \_ ->
                shown Parked (following "Which host?" "localhost")
                    |> Expect.all
                        [ Query.has [ exactText "Set aside. Click it to answer or leave it." ]
                        , Query.find [ part "follows-question" ] >> Query.has [ exactText "Which host?" ]
                        , Query.find [ part "follows-answer" ] >> Query.has [ exactText "localhost" ]
                        ]
        , test "has no quote when the card follows none" <|
            \_ ->
                shown Open Fixtures.card
                    |> Query.hasNot [ part "follows" ]
        ]


following : String -> String -> Board.Card
following question answer =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | follows = Just { card = "c9", question = question, answer = answer } }


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


shown : Answer -> Board.Card -> Query.Single ()
shown answer card =
    Piece.card
        { position = 1
        , card = card
        , answer = answer
        , place = NoPlace
        , details = \_ -> False
        , optionDetails = Nothing
        , onPick = \_ -> ()
        , onPark = ()
        , onType = \_ -> ()
        , onUse = ()
        , onEnter = ()
        , onToggle = \_ _ -> ()
        , onFocus = ()
        , onChip = ()
        , onFieldFocus = ()
        , onFieldBlur = ()
        , onPress = Decode.fail "no press is heard"
        , shift = Nothing
        , optionKeys = []
        , typed = ""
        , prefixes = [ "dk" ]
        , onBead = \_ -> ()
        , onBeadHover = \_ _ -> ()
        , onBeadLeave = ()
        , project = "/home/ba/workspace/blog"
        , onFile = \_ _ -> ()
        }
        |> Query.fromHtml
