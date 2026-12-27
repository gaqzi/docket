module KindTagTest exposing (suite)

{-| Each card shows the kind of work its ask came from as a tag, right after
its question. It alone has the class "kind-tag", which gives it a look of its
own beside the state tags; how that looks is e2e/card-states.spec.ts's. A card
of no kind has no such tag: PieceTest.elm's open card and ParkedFoldTest.elm's
parked one.
-}

import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Main
import Piece exposing (Answer(..), Place(..))
import Test exposing (Test, describe, test)
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, exactText, id)


suite : Test
suite =
    describe "the kind tag"
        [ headingOrder
        , test "two cards of one ask call both show its kind" <|
            \_ ->
                let
                    card : Board.Card
                    card =
                        Fixtures.card

                    dk9 : Board.Card
                    dk9 =
                        { card | source = "dk-9", kind = "security" }

                    view : Query.Single Main.Msg
                    view =
                        Main.update
                            (Main.BoardLoaded Nothing
                                (Ok
                                    { notifications = Nothing
                                    , reports = []
                                    , schedulerOn = False
                                    , schedulerRuns = []
                                    , feed = []
                                    , undo = Nothing
                                    , seq = 1
                                    , home = ""
                                    , running = []
                                    , prefixes = []
                                    , units = []
                                    , sessions = [ Fixtures.session [ dk9, { dk9 | id = "c2" } ] ]
                                    }
                                )
                            )
                            Fixtures.fresh
                            |> Tuple.first
                            |> Main.view
                            |> Query.fromHtml

                    showsSecurity : String -> Query.Single Main.Msg -> Expect.Expectation
                    showsSecurity cardId =
                        Query.find [ id cardId ]
                            >> Query.has [ attribute (Html.Attributes.attribute "data-part" "tag"), exactText "security" ]
                in
                view
                    |> Expect.all
                        [ showsSecurity "card-c1"
                        , showsSecurity "card-c2"
                        ]
        ]


{-| Each row lists what follows the question in the card's heading.
-}
headingOrder : Test
headingOrder =
    describe "comes right after the question, as written"
        (List.map
            (\( name, ( answer, place ), after ) ->
                test name <|
                    \_ ->
                        heading answer place
                            |> headingReads after
            )
            [ ( "on an open card, alone", ( Open, NoPlace ), [ kindTag ] )
            , ( "before Typing", ( Open, Typing "maybe" ), [ kindTag, tagged "Typing" ] )
            , ( "before Start here", ( Open, StartHere ), [ kindTag, tagged "Start here" ] )
            , ( "before Answered on a picked card", ( Picked "8080", NoPlace ), [ kindTag, answeredLabel ] )
            , ( "before Answered on a typed card", ( Typed "7070", NoPlace ), [ kindTag, answeredLabel ] )
            , ( "before parked on a folded card", ( Parked, NoPlace ), [ kindTag, tagged "parked" ] )
            ]
        )


kindTag : List Selector
kindTag =
    tagged "Spike" ++ [ class "tag", class "kind-tag" ]


tagged : String -> List Selector
tagged label =
    [ attribute (Html.Attributes.attribute "data-part" "tag"), exactText label ]


answeredLabel : List Selector
answeredLabel =
    [ class "answered-label", exactText "Answered" ]


headingReads : List (List Selector) -> Query.Single msg -> Expect.Expectation
headingReads after =
    Expect.all
        (Query.children []
            >> Query.count (Expect.equal (1 + List.length after))
            :: (Query.findAll [ class "kind-tag" ] >> Query.count (Expect.equal 1))
            :: (Query.children [] >> Query.index 0 >> Query.has [ attribute (Html.Attributes.attribute "data-part" "question") ])
            :: List.indexedMap (\i selectors -> Query.children [] >> Query.index (i + 1) >> Query.has selectors) after
        )


{-| The heading of a card of kind Spike: the first child of what
stands beside the card's gutter.
-}
heading : Answer -> Place -> Query.Single ()
heading answer place =
    let
        card : Board.Card
        card =
            Fixtures.card
    in
    Piece.card
        { position = 1
        , card = { card | kind = "Spike" }
        , answer = answer
        , place = place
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
        , earlier = { content = Piece.EarlierShort, onPress = () }
        , above = ""
        , shift = Nothing
        , optionKeys = []
        , typed = ""
        , prefixes = []
        , onBead = \_ -> ()
        , onBeadHover = \_ _ -> ()
        , onBeadLeave = ()
        , project = "/work/p"
        , onFile = \_ _ -> ()
        }
        |> Query.fromHtml
        |> Query.children []
        |> Query.index 1
        |> Query.children []
        |> Query.index 0
