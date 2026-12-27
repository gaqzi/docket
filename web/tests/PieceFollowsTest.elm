module PieceFollowsTest exposing (suite)

{-| A card that follows an earlier ask shows that ask's question and answer
above its own question. The quote is a button that opens the whole earlier
card in its place.
-}

import Board
import Expect
import Fixtures exposing (emptyDetail)
import Html.Attributes
import Json.Decode as Decode
import Piece exposing (Answer(..), Place(..))
import RichText
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (Selector, attribute, class, exactText, tag)
import TestQuery exposing (Child(..), childrenAre, dataPart)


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
                                [ Query.has [ dataPart "follows" ]
                                , Query.hasNot [ dataPart "question" ]
                                , Query.find [ dataPart "follows-question" ] >> Query.has [ exactText "Which host?" ]
                                , Query.find [ dataPart "follows-answer" ] >> Query.has [ exactText "localhost" ]
                                ]
                        , Query.index 1 >> Query.find [ dataPart "question" ] >> Query.has [ exactText "Which port?" ]
                        ]
        , test "shows the question alone while the quoted ask has no answer" <|
            \_ ->
                shown Open (following "Which host?" "")
                    |> Expect.all
                        [ Query.find [ dataPart "follows-question" ] >> Query.has [ exactText "Which host?" ]
                        , Query.hasNot [ dataPart "follows-answer" ]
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
                        [ Query.find [ dataPart "follows-question" ] >> childrenAre [ Holds (exactText question) ]
                        , Query.find [ dataPart "follows-answer" ] >> childrenAre [ Holds (exactText answer) ]
                        ]
        , test "shows the quote while it is set aside" <|
            \_ ->
                shown Parked (following "Which host?" "localhost")
                    |> Expect.all
                        [ Query.has [ exactText "Set aside. Click it to answer or leave it." ]
                        , Query.find [ dataPart "follows-question" ] >> Query.has [ exactText "Which host?" ]
                        , Query.find [ dataPart "follows-answer" ] >> Query.has [ exactText "localhost" ]
                        ]
        , test "has no quote when the card follows none" <|
            \_ ->
                shown Open Fixtures.card
                    |> Query.hasNot [ dataPart "follows" ]
        , test "the short quote is one button, closed, holding the question and the answer and nothing else" <|
            \_ ->
                quoteWith Piece.EarlierShort follower
                    |> Expect.all
                        [ childrenAre [ Holds (tag "button") ]
                        , Query.find [ tag "button" ]
                            >> Expect.all
                                [ Query.has [ expanded "false" ]
                                , childrenAre [ Holds (dataPart "follows-question"), Holds (dataPart "follows-answer") ]
                                ]
                        ]
        , test "a press on the short quote sends the press" <|
            \_ ->
                quoteWith Piece.EarlierShort follower
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect Pressed
        , test "a quote that names no card is not a button" <|
            \_ ->
                quoteWith Piece.EarlierShort { follower | follows = Just { card = "", question = "Which port?", answer = "9090" } }
                    |> Expect.all
                        [ Query.findAll [ tag "button" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ expanded "false" ] >> Query.count (Expect.equal 0)
                        , Query.find [ dataPart "follows-question" ] >> Query.has [ exactText "Which port?" ]
                        , Query.find [ dataPart "follows-answer" ] >> Query.has [ exactText "9090" ]
                        ]
        , describe "while the earlier card is on its way or was refused, the open quote says so last, under the question and answer"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            quoteWith row.content follower
                                |> Expect.all
                                    [ Query.find [ tag "button" ]
                                        >> Expect.all
                                            [ Query.has [ expanded "true" ]
                                            , Query.has [ exactText "Which port?" ]
                                            ]
                                    , Query.find [ dataPart "follows-answer" ] >> Query.has [ exactText "9090" ]
                                    , Query.children [] >> Query.index -1 >> Query.has [ dataPart "follows-status", exactText row.says ]
                                    , Query.hasNot [ dataPart "follows-briefing" ]
                                    ]
                )
                [ { name = "on its way", content = Piece.EarlierLoading, says = "Loading" }
                , { name = "refused", content = Piece.EarlierRefused "thread c1 is no longer in docket's log files", says = "thread c1 is no longer in docket's log files" }
                ]
            )
        , test "the open quote shows the question, briefing, options, suggestion and details in that order" <|
            \_ ->
                opened "9090" earlier
                    |> Expect.all
                        [ childrenAre
                            [ Holds (tag "button")
                            , Holds (dataPart "follows-briefing")
                            , Holds (dataPart "follows-options")
                            , Holds (dataPart "follows-suggestion")
                            , Holds (dataPart "follows-detail")
                            ]
                        , Query.find [ tag "button" ]
                            >> Expect.all
                                [ Query.has [ expanded "true" ]
                                , Query.find [ dataPart "follows-question" ] >> Query.has [ exactText "Which port?" ]
                                ]
                        , Query.find [ dataPart "follows-briefing" ] >> Query.has [ exactText "The server needs a port" ]
                        , Query.find [ dataPart "follows-suggestion" ]
                            >> Expect.all
                                [ Query.has [ exactText "Use 8080" ]
                                , Query.has [ exactText "It is free on every machine." ]
                                ]
                        , Query.find [ dataPart "follows-detail" ]
                            >> Expect.all
                                [ Query.has [ exactText "Today" ]
                                , Query.find [ tag "strong" ] >> Query.has [ exactText "4747" ]
                                ]
                        ]
        , describe "the open quote marks the option that answered, or else shows the answer below the options"
            (List.map
                (\row ->
                    test row.name <|
                        \_ ->
                            opened row.answer earlier
                                |> Expect.all
                                    [ Query.findAll [ dataPart "follows-option" ] >> textsAre [ "8080", "9090" ]
                                    , Query.findAll [ dataPart "follows-option", attribute (Html.Attributes.attribute "data-state" "answer") ] >> textsAre row.marked
                                    , Query.findAll [ dataPart "follows-answer" ] >> textsAre row.below
                                    ]
                )
                [ { name = "answered with an option", answer = "9090", marked = [ "9090" ], below = [] }
                , { name = "answered in the owner's own words", answer = "Neither, use 80", marked = [], below = [ "Neither, use 80" ] }
                , { name = "withdrawn or not answered", answer = "", marked = [], below = [] }
                ]
            )
        , test "an answer in the owner's own words stands between the options and the suggestion" <|
            \_ ->
                opened "Neither, use 80" earlier
                    |> childrenAre
                        [ Holds (tag "button")
                        , Holds (dataPart "follows-briefing")
                        , Holds (dataPart "follows-options")
                        , Holds (dataPart "follows-answer")
                        , Holds (dataPart "follows-suggestion")
                        , Holds (dataPart "follows-detail")
                        ]
        , test "a detail naming an option stands whole under it, every other after the why, and none is folded" <|
            \_ ->
                opened "9090"
                    { earlier
                        | details =
                            [ detail "Today" "We use 4747." Nothing
                            , detail "Firewall" "It blocks 9090." (Just "9090")
                            , detail "Gone" "It was 1234." (Just "1234")
                            ]
                    }
                    |> Expect.all
                        [ Query.findAll [ dataPart "follows-option" ]
                            >> Expect.all
                                [ Query.index 0 >> Query.hasNot [ exactText "Firewall" ]
                                , Query.index 1
                                    >> Expect.all
                                        [ Query.has [ exactText "Firewall" ]
                                        , Query.has [ exactText "It blocks 9090." ]
                                        ]
                                ]
                        , Query.findAll [ dataPart "follows-detail" ]
                            >> Expect.all
                                [ Query.count (Expect.equal 2)
                                , Query.index 0 >> Query.has [ exactText "Today" ]
                                , Query.index 0 >> Query.has [ exactText "We use 4747." ]
                                , Query.index 1 >> Query.has [ exactText "Gone" ]
                                , Query.index 1 >> Query.has [ exactText "It was 1234." ]
                                ]
                        , Query.findAll [ tag "details" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the briefing and the why are shown whole, none of them folded" <|
            \_ ->
                opened "9090"
                    { earlier
                        | briefing = "First part.\n\nSecond part."
                        , briefingDoc = [ paragraph "First part.", paragraph "Second part." ]
                        , why = "It is free.\n\nIt is known."
                        , whyDoc = [ paragraph "It is free.", paragraph "It is known." ]
                        , details = []
                    }
                    |> Expect.all
                        [ Query.find [ dataPart "follows-briefing" ] >> Query.has [ exactText "Second part." ]
                        , Query.find [ dataPart "follows-suggestion" ] >> Query.has [ exactText "It is known." ]
                        , Query.findAll [ tag "details" ] >> Query.count (Expect.equal 0)
                        ]
        , test "the earlier card's own quote stands above its question as plain text" <|
            \_ ->
                opened "9090" { earlier | follows = Just { card = "c0", question = "Which host?", answer = "localhost" } }
                    |> Expect.all
                        [ Query.children []
                            >> Query.index 0
                            >> Expect.all
                                [ Query.has [ dataPart "follows-earlier" ]
                                , Query.has [ exactText "Which host?" ]
                                , Query.has [ exactText "localhost" ]
                                ]
                        , Query.children [] >> Query.index 1 >> Query.has [ tag "button" ]
                        , Query.findAll [ tag "button" ] >> Query.count (Expect.equal 1)
                        ]
        , test "the earlier card is read-only: its question line is the only button, with no field and no number" <|
            \_ ->
                opened "9090" earlier
                    |> Expect.all
                        [ Query.findAll [ tag "button" ] >> Query.count (Expect.equal 1)
                        , Query.findAll [ tag "textarea" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ tag "input" ] >> Query.count (Expect.equal 0)
                        , Query.findAll [ class "position" ] >> Query.count (Expect.equal 0)
                        ]
        , test "a press on the open quote's question line sends the press" <|
            \_ ->
                opened "9090" earlier
                    |> Query.find [ tag "button" ]
                    |> Event.simulate Event.click
                    |> Event.expect Pressed
        , test "a press on text in the open quote sends nothing" <|
            \_ ->
                opened "9090" earlier
                    |> Expect.all
                        [ Query.has [ dataPart "follows-briefing" ]
                        , Query.find [ dataPart "follows-briefing" ]
                            >> Event.simulate Event.click
                            >> Event.toResult
                            >> Expect.err
                        ]
        , test "a bead link in the open quote opens the bead, as on a card" <|
            \_ ->
                opened "9090" { earlier | briefing = "See dk-9", briefingDoc = [ paragraph "See dk-9" ] }
                    |> Query.find [ dataPart "bead-link" ]
                    |> Event.simulate Event.click
                    |> Event.expect (BeadHeard "dk-9")
        ]


type Heard
    = Pressed
    | BeadHeard String
    | Other


follower : Board.Card
follower =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | id = "c2", question = "Which host?", follows = Just { card = "c1", question = "Which port?", answer = "9090" } }


earlier : Board.Card
earlier =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base
        | status = Board.Sent
        , briefing = "The server needs a port"
        , briefingDoc = [ paragraph "The server needs a port" ]
        , details =
            [ { emptyDetail
                | title = "Today"
                , body = "We use **4747**."
                , bodyDoc = [ RichText.Paragraph [ RichText.Text "We use ", RichText.Strong [ RichText.Text "4747" ], RichText.Text "." ] ]
              }
            ]
    }


detail : String -> String -> Maybe String -> Board.Detail
detail title body option =
    { emptyDetail | title = title, body = body, bodyDoc = [ paragraph body ], option = option }


paragraph : String -> RichText.Block
paragraph words =
    RichText.Paragraph [ RichText.Text words ]


{-| The follower's quote, open on the earlier card, its quoted answer this one.
-}
opened : String -> Board.Card -> Query.Single Heard
opened answer card =
    quoteWith (Piece.EarlierShown card) { follower | follows = Just { card = "c1", question = "Which port?", answer = answer } }


quoteWith : Piece.Earlier -> Board.Card -> Query.Single Heard
quoteWith content card =
    drawnCard Open content card
        |> Query.find [ dataPart "follows" ]


expanded : String -> Selector
expanded value =
    attribute (Html.Attributes.attribute "aria-expanded" value)


textsAre : List String -> Query.Multiple msg -> Expect.Expectation
textsAre texts =
    Expect.all
        (Query.count (Expect.equal (List.length texts))
            :: List.indexedMap (\index words -> Query.index index >> Query.has [ exactText words ]) texts
        )


following : String -> String -> Board.Card
following question answer =
    let
        base : Board.Card
        base =
            Fixtures.card
    in
    { base | follows = Just { card = "c9", question = question, answer = answer } }


shown : Answer -> Board.Card -> Query.Single Heard
shown answer card =
    drawnCard answer Piece.EarlierShort card


drawnCard : Answer -> Piece.Earlier -> Board.Card -> Query.Single Heard
drawnCard answer content card =
    Piece.card
        { position = 1
        , card = card
        , answer = answer
        , place = NoPlace
        , details = \_ -> False
        , optionDetails = Nothing
        , onPick = \_ -> Other
        , onPark = Other
        , onType = \_ -> Other
        , onUse = Other
        , onEnter = Other
        , onToggle = \_ _ -> Other
        , onFocus = Other
        , onChip = Other
        , onFieldFocus = Other
        , onFieldBlur = Other
        , onPress = Decode.fail "no press is heard"
        , earlier = { content = content, onPress = Pressed }
        , above = ""
        , shift = Nothing
        , optionKeys = []
        , typed = ""
        , prefixes = [ "dk" ]
        , onBead = BeadHeard
        , onBeadHover = \_ _ -> Other
        , onBeadLeave = Other
        , project = "/home/ba/workspace/blog"
        , onFile = \_ _ -> Other
        }
        |> Query.fromHtml
