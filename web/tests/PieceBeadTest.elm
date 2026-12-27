module PieceBeadTest exposing (suite)

import Bead exposing (Bead)
import Board
import Expect
import Fixtures exposing (emptyDetail)
import Html
import Html.Attributes
import Json.Decode as Decode
import Json.Encode as Encode
import Piece exposing (Activity(..), Answer(..), BeadContent(..), BeadTitle(..), Place(..))
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (attribute, class, exactText, style, tag, text)
import TestQuery exposing (dataPart, dataPiece, dataState)


type Msg
    = OpenedBead String
    | HoveredBead String Piece.Anchor
    | LeftBead
    | ClosedMsg
    | OtherMsg


suite : Test
suite =
    describe "bead ids in pieces"
        [ cardLinks
        , stackLinks
        , panelSuite
        , hoverSuite
        , titleSuite
        ]


cardLinks : Test
cardLinks =
    describe "Piece.card ids"
        [ test "an id in the question is a bead-link a holding exactly the id, the rest stays text" <|
            \_ ->
                cardWith (\c -> { c | question = "Does sh-12 need the flag?" })
                    |> Query.find [ dataPart "question" ]
                    |> Expect.all
                        [ Query.find [ dataPart "bead-link" ] >> Expect.all [ Query.has [ tag "a", exactText "sh-12" ] ]
                        , Query.has [ text "Does ", text " need the flag?" ]
                        , Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 1)
                        ]
        , test "clicking the link sends the id to onBead" <|
            \_ ->
                cardWith (\c -> { c | question = "Does sh-12 need the flag?" })
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (OpenedBead "sh-12")
        , test "a dotted id of another prefix links whole and a trailing dot stays outside" <|
            \_ ->
                cardWith (\c -> { c | question = "Take it from bl-3.1." })
                    |> Query.find [ dataPart "bead-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "bl-3.1" ]
                        , Event.simulate Event.click >> Event.expect (OpenedBead "bl-3.1")
                        ]
        , test "an unknown prefix stays plain text" <|
            \_ ->
                cardWith (\c -> { c | question = "Does x-12 cover it?" })
                    |> Expect.all
                        [ Query.hasNot [ dataPart "bead-link" ]
                        , Query.has [ text "Does x-12 cover it?" ]
                        ]
        , test "with no known prefixes nothing links" <|
            \_ ->
                cardWithPrefixes [] (\c -> { c | question = "Does sh-12 need the flag?" })
                    |> Query.hasNot [ dataPart "bead-link" ]
        , test "an id in the recommendation links" <|
            \_ ->
                cardWith (\c -> { c | recommendation = "Follow sh-12" })
                    |> Query.findAll [ class "why" ]
                    |> Query.index 0
                    |> Query.find [ dataPart "bead-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "sh-12" ]
                        , Event.simulate Event.click >> Event.expect (OpenedBead "sh-12")
                        ]
        , test "an id in the why links" <|
            \_ ->
                cardWith (\c -> { c | whyDoc = RichText.fromText "Because of bl-3.1" })
                    |> Query.find [ class "why" ]
                    |> Query.find [ dataPart "bead-link" ]
                    |> Expect.all
                        [ Query.has [ exactText "bl-3.1" ]
                        , Event.simulate Event.click >> Event.expect (OpenedBead "bl-3.1")
                        ]
        , test "an id in an option links and keeps the rest of the option" <|
            \_ ->
                cardWith (\c -> { c | options = [ "plain", "wait for sh-12" ] })
                    |> Expect.all
                        [ Query.find [ dataPart "bead-link" ] >> Query.has [ tag "a", exactText "sh-12" ]
                        , Query.has [ text "wait for " ]
                        , Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 1)
                        ]
        , test "an id in a detail's title and body links" <|
            \_ ->
                cardWith (\c -> { c | details = [ { emptyDetail | title = "About sh-12", body = "See bl-3.1 too", bodyDoc = RichText.fromText "See bl-3.1 too" } ] })
                    |> Expect.all
                        [ Query.findAll [ dataPart "bead-link" ] >> Query.count (Expect.equal 2)
                        , Query.has [ dataPart "bead-link", exactText "sh-12" ]
                        , Query.has [ dataPart "bead-link", exactText "bl-3.1" ]
                        ]
        , test "an id in a detail tied to an option links" <|
            \_ ->
                cardWith (\c -> { c | options = [ "a", "b" ], details = [ { emptyDetail | title = "Why a", body = "Tracked in sh-7", bodyDoc = RichText.fromText "Tracked in sh-7", option = Just "a" } ] })
                    |> Query.has [ dataPart "bead-link", exactText "sh-7" ]
        , test "the same id twice in one text is two links" <|
            \_ ->
                cardWith (\c -> { c | question = "sh-1 or sh-1?" })
                    |> Query.findAll [ dataPart "bead-link" ]
                    |> Query.count (Expect.equal 2)
        ]


stackLinks : Test
stackLinks =
    describe "Piece.stack ids"
        [ test "an id in a source's briefing is a bead-link that sends the id to onBead" <|
            \_ ->
                stackWithBriefing [ "sh", "bl" ] "the cart, see sh-12"
                    |> Query.find [ dataPart "bead-link" ]
                    |> Expect.all
                        [ Query.has [ tag "a", exactText "sh-12" ]
                        , Event.simulate Event.click >> Event.expect (OpenedBead "sh-12")
                        ]
        , test "the briefing's other words stay text" <|
            \_ ->
                stackWithBriefing [ "sh" ] "the cart, see sh-12"
                    |> Query.has [ text "the cart, see " ]
        , test "an unknown id in a briefing stays plain text" <|
            \_ ->
                stackWithBriefing [ "sh" ] "the cart, see x-12"
                    |> Expect.all
                        [ Query.hasNot [ dataPart "bead-link" ]
                        , Query.has [ text "the cart, see x-12" ]
                        ]
        ]


panelSuite : Test
panelSuite =
    describe "Piece.beadPanel"
        [ test "it is the bead-panel piece" <|
            \_ ->
                panel (BeadShown full)
                    |> Query.has [ dataPiece "bead-panel" ]
        , test "it is loading with just the id and a close button" <|
            \_ ->
                panel BeadLoading
                    |> Expect.all
                        [ Query.has [ dataPiece "bead-panel", dataState "loading" ]
                        , Query.find [ dataPart "id" ] >> Query.has [ exactText "sh-12" ]
                        , Query.has [ dataPart "close" ]
                        , Query.hasNot [ dataPart "title" ]
                        , Query.hasNot [ dataPart "status" ]
                        ]
        , test "shown it holds the id, title and status" <|
            \_ ->
                panel (BeadShown full)
                    |> Expect.all
                        [ Query.has [ dataState "shown" ]
                        , Query.find [ dataPart "id" ] >> Query.has [ exactText "sh-12" ]
                        , Query.find [ dataPart "title" ] >> Query.has [ exactText "Ship the cart" ]
                        , Query.find [ dataPart "status" ] >> Query.has [ exactText "open" ]
                        ]
        , test "shown it holds each label as a tag of its own, between the title and the status, in the order given" <|
            \_ ->
                panel (BeadShown full)
                    |> Expect.all
                        [ Query.children []
                            >> Expect.all
                                [ Query.index 1 >> Query.has [ dataPart "title" ]
                                , Query.index 2 >> Query.has [ dataPart "labels" ]
                                , Query.index 3 >> Query.has [ dataPart "status" ]
                                ]
                        , Query.find [ dataPart "labels" ]
                            >> Query.children []
                            >> Expect.all
                                [ Query.count (Expect.equal 3)
                                , Query.index 0 >> Query.has [ dataPart "label", exactText "triage" ]
                                , Query.index 1 >> Query.has [ dataPart "label", exactText "area:cart" ]
                                , Query.index 2 >> Query.has [ dataPart "label", exactText "ready:dispatch" ]
                                ]
                        ]
        , test "a bead with no labels has no element for them, so the status directly follows the title" <|
            \_ ->
                panel (BeadShown { full | labels = [] })
                    |> Expect.all
                        [ Query.hasNot [ dataPart "labels" ]
                        , Query.children []
                            >> Expect.all
                                [ Query.index 1 >> Query.has [ dataPart "title" ]
                                , Query.index 2 >> Query.has [ dataPart "status" ]
                                ]
                        ]
        , test "shown it holds description, design, acceptance criteria and notes" <|
            \_ ->
                panel (BeadShown full)
                    |> Expect.all
                        [ Query.find [ dataPart "description" ] >> Query.has [ text "Carts are kept a day." ]
                        , Query.find [ dataPart "design" ] >> Query.has [ text "Use a cookie." ]
                        , Query.find [ dataPart "acceptance-criteria" ] >> Query.has [ text "Cart survives a reload." ]
                        , Query.find [ dataPart "notes" ] >> Query.has [ text "Asked on Monday." ]
                        ]
        , test "a field the bead lacks is not shown" <|
            \_ ->
                panel (BeadShown { full | design = Nothing, notes = Nothing })
                    |> Expect.all
                        [ Query.has [ dataPart "description" ]
                        , Query.has [ dataPart "acceptance-criteria" ]
                        , Query.hasNot [ dataPart "design" ]
                        , Query.hasNot [ dataPart "notes" ]
                        ]
        , test "a bead with only a title and status shows no field" <|
            \_ ->
                panel (BeadShown { full | description = Nothing, design = Nothing, acceptanceCriteria = Nothing, notes = Nothing })
                    |> Expect.all
                        [ Query.has [ dataPart "title" ]
                        , Query.hasNot [ dataPart "description" ]
                        , Query.hasNot [ dataPart "design" ]
                        , Query.hasNot [ dataPart "acceptance-criteria" ]
                        , Query.hasNot [ dataPart "notes" ]
                        ]
        , test "line breaks are kept: the raw text in an element that preserves white space" <|
            \_ ->
                panel (BeadShown { full | description = Just "line one\nline two\n\n- item" })
                    |> Query.find [ dataPart "description" ]
                    |> Expect.all
                        [ Query.has [ text "line one\nline two\n\n- item" ]
                        , Query.has [ attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        ]
        , test "every field keeps its line breaks the same way" <|
            \_ ->
                panel (BeadShown { full | design = Just "a\nb", acceptanceCriteria = Just "c\nd", notes = Just "e\nf" })
                    |> Expect.all
                        [ Query.find [ dataPart "design" ] >> Query.has [ text "a\nb", attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        , Query.find [ dataPart "acceptance-criteria" ] >> Query.has [ text "c\nd", attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        , Query.find [ dataPart "notes" ] >> Query.has [ text "e\nf", attribute (Html.Attributes.style "white-space" "pre-wrap") ]
                        ]
        , test "the error state shows the error text and the id, and no bead fields" <|
            \_ ->
                panel (BeadFailed "sh-99 was not found in /work/shop")
                    |> Expect.all
                        [ Query.has [ dataState "error" ]
                        , Query.find [ dataPart "error" ] >> Query.has [ exactText "sh-99 was not found in /work/shop" ]
                        , Query.hasNot [ dataPart "title" ]
                        , Query.hasNot [ dataPart "status" ]
                        , Query.hasNot [ dataPart "description" ]
                        ]
        , test "the close button sends onClose in every state" <|
            \_ ->
                [ BeadLoading, BeadShown full, BeadFailed "no" ]
                    |> List.map
                        (\content ->
                            panel content
                                |> Query.find [ dataPart "close" ]
                                |> Event.simulate Event.click
                                |> Event.toResult
                        )
                    |> Expect.equal [ Ok ClosedMsg, Ok ClosedMsg, Ok ClosedMsg ]
        , test "the close control is a button" <|
            \_ ->
                panel (BeadShown full)
                    |> Query.find [ dataPart "close" ]
                    |> Query.has [ tag "button" ]
        ]


hoverSuite : Test
hoverSuite =
    describe "hovering a bead link"
        [ test "entering the link sends the id and the anchor summed up the offset parents" <|
            \_ ->
                cardWith (\c -> { c | question = "Does sh-12 need the flag?" })
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "mouseenter" (enterEvent 10 20 16 (offsetParent 100 200 (offsetParent 1000 2000 Encode.null))))
                    |> Event.expect (HoveredBead "sh-12" { left = 1110, bottom = 2236 })
        , test "a link with no offset parent anchors on its own offsets" <|
            \_ ->
                cardWith (\c -> { c | question = "Does sh-12 need the flag?" })
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "mouseenter" (enterEvent 7 30 18 Encode.null))
                    |> Event.expect (HoveredBead "sh-12" { left = 7, bottom = 48 })
        , test "leaving the link sends onBeadLeave" <|
            \_ ->
                cardWith (\c -> { c | question = "Does sh-12 need the flag?" })
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "mouseleave" (Encode.object []))
                    |> Event.expect LeftBead
        , test "a link in a source's briefing sends the hover with its id" <|
            \_ ->
                stackWithBriefing [ "sh" ] "the cart, see sh-12"
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "mouseenter" (enterEvent 5 6 7 Encode.null))
                    |> Event.expect (HoveredBead "sh-12" { left = 5, bottom = 13 })
        , test "a link in a source's briefing sends onBeadLeave on leaving" <|
            \_ ->
                stackWithBriefing [ "sh" ] "the cart, see sh-12"
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate (Event.custom "mouseleave" (Encode.object []))
                    |> Event.expect LeftBead
        ]


enterEvent : Int -> Int -> Int -> Encode.Value -> Encode.Value
enterEvent left top height parent =
    Encode.object
        [ ( "target"
          , Encode.object
                [ ( "offsetLeft", Encode.int left )
                , ( "offsetTop", Encode.int top )
                , ( "offsetHeight", Encode.int height )
                , ( "offsetParent", parent )
                ]
          )
        ]


offsetParent : Int -> Int -> Encode.Value -> Encode.Value
offsetParent left top parent =
    Encode.object
        [ ( "offsetLeft", Encode.int left )
        , ( "offsetTop", Encode.int top )
        , ( "offsetParent", parent )
        ]


titleSuite : Test
titleSuite =
    describe "Piece.beadTitle"
        [ test "a shown title is the bead-title piece in the title state holding only the text" <|
            \_ ->
                titleBox Nothing (TitleShown "Ship the cart")
                    |> Query.has [ dataPiece "bead-title", dataState "title", exactText "Ship the cart" ]
        , test "a failed title is the bead-title piece in the error state holding only the text" <|
            \_ ->
                titleBox Nothing (TitleFailed "sh-99 was not found in /work/shop")
                    |> Query.has [ dataPiece "bead-title", dataState "error", exactText "sh-99 was not found in /work/shop" ]
        , test "with no anchor only the box is drawn, with no positioning wrapper" <|
            \_ ->
                titleBox Nothing (TitleShown "Ship the cart")
                    |> Expect.all
                        [ Query.hasNot [ class "bead-title-place" ]
                        , Query.has [ dataPiece "bead-title" ]
                        ]
        , test "with an anchor the box sits in a wrapper placed at the link's bottom" <|
            \_ ->
                titleBox (Just { left = 110, bottom = 236 }) (TitleShown "Ship the cart")
                    |> Expect.all
                        [ Query.has [ class "bead-title-place", style "position" "absolute", style "top" "236px", style "pointer-events" "none" ]
                        , Query.find [ dataPiece "bead-title" ] >> Query.has [ dataState "title", exactText "Ship the cart" ]
                        ]
        , test "with an anchor a spacer as wide as the link's left edge, which can shrink, comes before the box, which cannot" <|
            \_ ->
                titleBox (Just { left = 110, bottom = 236 }) (TitleShown "Ship the cart")
                    |> Query.children []
                    |> Expect.all
                        [ Query.count (Expect.equal 2)
                        , Query.index 0 >> Query.has [ style "flex-basis" "110px", style "flex-shrink" "1" ]
                        , Query.index 1 >> Query.has [ dataPiece "bead-title", style "flex-shrink" "0" ]
                        ]
        ]


titleBox : Maybe Piece.Anchor -> BeadTitle -> Query.Single Msg
titleBox anchor content =
    Piece.beadTitle { anchor = anchor, content = content }
        |> Query.fromHtml


full : Bead
full =
    { id = "sh-12"
    , title = "Ship the cart"
    , status = "open"
    , description = Just "Carts are kept a day."
    , design = Just "Use a cookie."
    , acceptanceCriteria = Just "Cart survives a reload."
    , notes = Just "Asked on Monday."
    , labels = [ "triage", "area:cart", "ready:dispatch" ]
    }


panel : BeadContent -> Query.Single Msg
panel content =
    Piece.beadPanel { id = "sh-12", content = content, onClose = ClosedMsg }
        |> Query.fromHtml


cardWith : (Board.Card -> Board.Card) -> Query.Single Msg
cardWith change =
    cardWithPrefixes [ "sh", "bl" ] change


cardWithPrefixes : List String -> (Board.Card -> Board.Card) -> Query.Single Msg
cardWithPrefixes prefixes change =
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
        , prefixes = prefixes
        , onBead = OpenedBead
        , onBeadHover = \id anchor -> HoveredBead id anchor
        , onBeadLeave = LeftBead
        , project = "/work/p"
        , onFile = \path _ -> OpenedBead path
        }
        |> Query.fromHtml


stackWithBriefing : List String -> String -> Query.Single Msg
stackWithBriefing prefixes briefing =
    Piece.stack
        { session = "session-a"
        , activity = Inactive
        , sources = [ ( "one", Just { name = "story-1", title = Nothing, briefing = RichText.fromText briefing, open = False, cards = [ ( "one", Html.p [] [ Html.text "card one" ] ) ] } ) ]
        , answered = 0
        , total = 1
        , sending = Nothing
        , refused = Nothing
        , onSend = OtherMsg
        , prefixes = prefixes
        , onBead = OpenedBead
        , onBeadHover = \id anchor -> HoveredBead id anchor
        , onBeadLeave = LeftBead
        , onToggleBriefing = \_ _ -> OtherMsg
        , waitingOpen = False
        , onToggleWaiting = \_ -> OtherMsg
        , project = "/work/p"
        , onFile = \path _ -> OpenedBead path
        , waiting = Nothing
        }
        |> Query.fromHtml
