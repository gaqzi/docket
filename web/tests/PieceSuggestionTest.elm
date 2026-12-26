module PieceSuggestionTest exposing (suite)

import Board
import Expect
import Fixtures
import Html.Attributes
import Json.Decode as Decode
import Piece exposing (Answer(..), Place(..))
import RichText exposing (Align(..), Block(..), Inline(..), LinkKind(..))
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, exactText, id, tag, text)


type Msg
    = OpenedBead String
    | HoveredBead String
    | LeftBead
    | OpenedFile String (Maybe Int)
    | OtherMsg


suite : Test
suite =
    describe "the suggestion of a card"
        [ sentenceSuite
        , restSuite
        , linkSuite
        ]


sentenceSuite : Test
sentenceSuite =
    describe "the recommendation is labelled and runs into its why"
        [ test "c2 reads Suggested, the recommendation, one space and the why, the labelled recommendation alone strong" <|
            \_ ->
                cardOf
                    (\c ->
                        { c
                            | id = "c2"
                            , recommendation = "Retry 3 times over an hour, then flag the order."
                            , why = "Most failures are the mail provider's short outages."
                            , whyDoc = RichText.fromText "Most failures are the mail provider's short outages."
                        }
                    )
                    |> Expect.all
                        [ Query.has [ id "card-c2" ]
                        , line
                            >> Expect.all
                                [ Query.has [ tag "div" ]
                                , Query.children []
                                    >> Expect.all
                                        [ Query.count (Expect.equal 3)
                                        , Query.index 0 >> Query.has [ tag "strong" ]
                                        , Query.index 0
                                            >> Query.children []
                                            >> Expect.all
                                                [ Query.count (Expect.equal 2)
                                                , Query.index 0 >> Query.has [ exactText "Suggested: " ]
                                                , Query.index 1 >> Query.has [ exactText "Retry 3 times over an hour, then flag the order." ]
                                                ]
                                        , Query.index 1 >> Query.has [ exactText " " ]
                                        , Query.index 2 >> Query.has [ exactText "Most failures are the mail provider's short outages." ]
                                        ]
                                ]
                        ]
        , describe "with exactly one space whatever the recommendation ends with"
            (List.map joinsByOneSpace
                [ ( "no punctuation", "Use 8080" )
                , ( "a question mark", "Why not 8080?" )
                , ( "a closing bracket", "Use 8080 (the old one)" )
                , ( "a colon", "Do this:" )
                ]
            )
        , test "the first paragraph's inlines are drawn on the line, with no p" <|
            \_ ->
                cardOf
                    (withWhy
                        [ Paragraph
                            [ Text "read "
                            , Code "go.mod"
                            , Emphasis [ Text "first" ]
                            , Strong [ Text "then" ]
                            , Strike [ Text "never" ]
                            , Break
                            , Link Path "web/cart.go" [ Text "the cart" ]
                            ]
                        ]
                    )
                    |> line
                    |> Expect.all
                        [ Query.hasNot [ tag "p" ]
                        , Query.children []
                            >> Expect.all
                                [ Query.count (Expect.equal 9)
                                , Query.index 1 >> Query.has [ exactText " " ]
                                , Query.index 2 >> Query.has [ exactText "read " ]
                                , Query.index 3 >> Query.has [ tag "code", exactText "go.mod" ]
                                , Query.index 4 >> Query.has [ tag "em", exactText "first" ]
                                , Query.index 5 >> Query.has [ tag "strong", exactText "then" ]
                                , Query.index 6 >> Query.has [ tag "s", exactText "never" ]
                                , Query.index 7 >> Query.has [ tag "br" ]
                                , Query.index 8 >> Query.has [ part "path-link", exactText "the cart" ]
                                ]
                        ]
        , test "the line and the rest are drawn from the why's doc and not from its raw text" <|
            \_ ->
                cardOf (\c -> { c | why = "legacy", whyDoc = [ Paragraph [ Text "drawn" ], Paragraph [ Text "and more" ] ] })
                    |> Expect.all
                        [ line >> Query.has [ exactText "drawn" ]
                        , rest >> Query.has [ exactText "and more" ]
                        , Query.hasNot [ text "legacy" ]
                        ]
        ]


restSuite : Test
restSuite =
    describe "what of the why goes below the line"
        [ test "a why of one paragraph leaves nothing below" <|
            \_ ->
                cardOf (withWhy [ Paragraph [ Text "One." ] ])
                    |> Expect.all
                        [ line >> Query.has [ exactText "One." ]
                        , Query.findAll [ class "why" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ part "rich-text" ] >> Query.count (Expect.equal 0)
                        ]
        , test "of several paragraphs the first is on the line and the others are below, apart and in order" <|
            \_ ->
                cardOf (withWhy [ Paragraph [ Text "One." ], Paragraph [ Text "Two." ], Paragraph [ Text "Three." ] ])
                    |> Expect.all
                        [ line
                            >> Expect.all
                                [ Query.has [ exactText "One." ]
                                , Query.hasNot [ text "Two." ]
                                , Query.hasNot [ text "Three." ]
                                ]
                        , rest
                            >> Expect.all
                                [ Query.hasNot [ text "One." ]
                                , Query.findAll [ tag "p" ]
                                    >> Expect.all
                                        [ Query.count (Expect.equal 2)
                                        , Query.index 0 >> Query.has [ exactText "Two." ]
                                        , Query.index 1 >> Query.has [ exactText "Three." ]
                                        ]
                                ]
                        ]
        , test "of several paragraphs the card holds the line, then the rest, then the options" <|
            \_ ->
                cardOf (withWhy [ Paragraph [ Text "One." ], Paragraph [ Text "Two." ] ])
                    |> Query.children [ tag "div" ]
                    |> Query.first
                    |> Query.children []
                    |> Expect.all
                        [ Query.index 1 >> Query.has [ class "why", part "suggestion" ]
                        , Query.index 2
                            >> Expect.all
                                [ Query.has [ class "why" ]
                                , Query.find [ part "rich-text" ] >> Query.has [ exactText "Two." ]
                                ]
                        , Query.index 3 >> Query.has [ class "options" ]
                        ]
        , test "a paragraph before a list stays on the line and the list is below" <|
            \_ ->
                cardOf (withWhy [ Paragraph [ Text "Two steps:" ], ListBlock { ordered = False, start = 0, items = [ item "run it" ] } ])
                    |> Expect.all
                        [ line
                            >> Expect.all
                                [ Query.has [ exactText "Two steps:" ]
                                , Query.hasNot [ tag "ul" ]
                                ]
                        , rest
                            >> Expect.all
                                [ Query.has [ tag "ul" ]
                                , Query.hasNot [ text "Two steps:" ]
                                ]
                        ]
        , describe "a why that starts with anything but a paragraph is all below, the recommendation alone on the line"
            (List.map goesBelow
                [ ( "a list", ListBlock { ordered = False, start = 0, items = [ item "first" ] }, [ tag "ul" ] )
                , ( "a code block", CodeBlock { language = "go", tokens = [ { class = "", text = "first" } ] }, [ tag "pre" ] )
                , ( "a table", Table { align = [ AlignNone ], head = [ [ Text "first" ] ], rows = [] }, [ tag "table" ] )
                , ( "a quote", Quote [ Paragraph [ Text "first" ] ], [ tag "blockquote" ] )
                , ( "a heading", Heading 2 [ Text "first" ], [ class "md-heading" ] )
                , ( "a rule", Rule, [ tag "hr" ] )
                ]
            )
        , test "an empty why leaves the recommendation alone, with nothing below" <|
            \_ ->
                cardOf (withWhy [])
                    |> Expect.all
                        [ line >> Query.children [] >> Query.count (Expect.equal 1)
                        , Query.findAll [ class "why" ] >> Query.count (Expect.equal 1)
                        ]
        ]


linkSuite : Test
linkSuite =
    describe "a link on the suggestion line"
        [ test "a bead id in the recommendation is a link in the strong part that opens, hovers and leaves" <|
            \_ ->
                cardOf (\c -> { c | recommendation = "Follow dk-12" })
                    |> line
                    |> Query.find [ tag "strong" ]
                    |> Query.find [ part "bead-link" ]
                    |> Expect.all
                        [ Query.has [ tag "a", exactText "dk-12" ]
                        , Event.simulate Event.click >> Event.expect (OpenedBead "dk-12")
                        , Event.simulate Event.mouseLeave >> Event.expect LeftBead
                        ]
        , test "a path in the recommendation is a link in the strong part, one space before the why" <|
            \_ ->
                cardOf (\c -> { c | recommendation = "Follow web/cart.go" })
                    |> line
                    |> Expect.all
                        [ Query.find [ tag "strong" ]
                            >> Query.find [ part "file-link" ]
                            >> Event.simulate Event.click
                            >> Event.expect (OpenedFile "web/cart.go" Nothing)
                        , Query.children [] >> Query.index 1 >> Query.has [ exactText " " ]
                        ]
        , test "a bead id in the why's first paragraph is a link on the line that opens and leaves" <|
            \_ ->
                cardOf (withWhy [ Paragraph [ Text "Because of dk-12" ] ])
                    |> line
                    |> Query.find [ part "bead-link" ]
                    |> Expect.all
                        [ Query.has [ tag "a", exactText "dk-12" ]
                        , Event.simulate Event.click >> Event.expect (OpenedBead "dk-12")
                        , Event.simulate Event.mouseLeave >> Event.expect LeftBead
                        ]
        , test "a path in the why's first paragraph is a link on the line that opens at its line" <|
            \_ ->
                cardOf (withWhy [ Paragraph [ Text "see web/cart.go:12" ] ])
                    |> line
                    |> Query.find [ part "file-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedFile "web/cart.go" (Just 12))
        , test "a web link in the why's first paragraph is an a on the line" <|
            \_ ->
                cardOf (withWhy [ Paragraph [ Link Web "https://example.com" [ Text "the docs" ] ] ])
                    |> line
                    |> Query.find [ tag "a" ]
                    |> Query.has
                        [ attribute (Html.Attributes.href "https://example.com")
                        , attribute (Html.Attributes.target "_blank")
                        , attribute (Html.Attributes.rel "noopener noreferrer")
                        , exactText "the docs"
                        ]
        ]



-- helpers


line : Query.Single Msg -> Query.Single Msg
line =
    Query.find [ class "why", part "suggestion" ]


{-| The second why of a card, which follows the suggestion line and holds the
rich text of what is not on it.
-}
rest : Query.Single Msg -> Query.Single Msg
rest =
    Query.findAll [ class "why" ]
        >> Query.index 1
        >> Query.find [ part "rich-text" ]


withWhy : RichText.Doc -> Board.Card -> Board.Card
withWhy doc shown =
    { shown | whyDoc = doc }


item : String -> RichText.Item
item words =
    { task = Nothing, blocks = [ Paragraph [ Text words ] ] }


joinsByOneSpace : ( String, String ) -> Test
joinsByOneSpace ( name, recommendation ) =
    test name <|
        \_ ->
            cardOf (\c -> { c | recommendation = recommendation, whyDoc = [ Paragraph [ Text "It is free." ] ] })
                |> line
                |> Query.children []
                |> Expect.all
                    [ Query.count (Expect.equal 3)
                    , Query.index 0 >> Query.children [] >> Query.index 1 >> Query.has [ exactText recommendation ]
                    , Query.index 1 >> Query.has [ exactText " " ]
                    , Query.index 2 >> Query.has [ exactText "It is free." ]
                    ]


{-| The first block is followed by a paragraph, which must not be pulled up.
-}
goesBelow : ( String, Block, List Selector ) -> Test
goesBelow ( name, first, drawn ) =
    test name <|
        \_ ->
            cardOf (withWhy [ first, Paragraph [ Text "after" ] ])
                |> Expect.all
                    [ line
                        >> Expect.all
                            [ Query.children []
                                >> Expect.all
                                    [ Query.count (Expect.equal 1)
                                    , Query.index 0 >> Query.has [ tag "strong" ]
                                    ]
                            , Query.hasNot [ text "first" ]
                            , Query.hasNot [ text "after" ]
                            ]
                    , rest
                        >> Query.children []
                        >> Expect.all
                            [ Query.count (Expect.equal 2)
                            , Query.index 0 >> Query.has drawn
                            , Query.index 1 >> Query.has [ tag "p", exactText "after" ]
                            ]
                    ]


part : String -> Selector
part name =
    attribute (Html.Attributes.attribute "data-part" name)


cardOf : (Board.Card -> Board.Card) -> Query.Single Msg
cardOf change =
    Piece.card
        { position = 1
        , card = change Fixtures.card
        , answer = Open
        , place = NoPlace
        , details = \_ -> True
        , optionDetails = Nothing
        , onPick = \_ -> OtherMsg
        , onPark = OtherMsg
        , onType = \_ -> OtherMsg
        , onUse = OtherMsg
        , onEnter = OtherMsg
        , onToggle = \_ _ -> OtherMsg
        , onFocus = OtherMsg
        , onChip = OtherMsg
        , onFieldFocus = OtherMsg
        , onFieldBlur = OtherMsg
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = Piece.EarlierShort, onPress = OtherMsg }
        , above = ""
        , shift = Nothing
        , optionKeys = [ "a", "b" ]
        , typed = ""
        , prefixes = [ "dk" ]
        , onBead = OpenedBead
        , onBeadHover = \beadId _ -> HoveredBead beadId
        , onBeadLeave = LeftBead
        , project = "/work/shop"
        , onFile = OpenedFile
        }
        |> Query.fromHtml
