module Kit.ControlsTest exposing (suite)

import Expect
import Fixtures
import Json.Encode as Encode
import Kit.Controls as Controls
import Test exposing (Test, describe, test)
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (id, tag)
import Threads.CardView as CardView exposing (Answer(..))
import ViewFixtures exposing (keydown)


type Msg
    = EnteredMsg
    | SentMsg
    | ShiftPressedMsg
    | ShiftReleasedMsg
    | OtherMsg


suite : Test
suite =
    describe "Controls"
        [ shiftSuite
        ]


shiftSuite : Test
shiftSuite =
    describe "Shift in the text boxes"
        (List.map
            (\textBox ->
                describe textBox.name
                    [ describe "Enter on a phone saves unless Shift is held down with it, or was pressed since the text last changed"
                        (List.map
                            (\row ->
                                test row.name <|
                                    \_ ->
                                        textBox.draw (onAPhone { pressed = row.pressed, held = row.held })
                                            |> Event.simulate (keydown "Enter" row.shiftKey)
                                            |> row.expect textBox.save
                            )
                            [ { name = "no Shift saves", shiftKey = False, held = False, pressed = False, expect = savesWithNoNewLine }
                            , { name = "the phone's own Shift saves", shiftKey = True, held = False, pressed = False, expect = savesWithNoNewLine }
                            , { name = "Shift held down with Enter is left to the browser", shiftKey = True, held = True, pressed = False, expect = leftToTheBrowser }
                            , { name = "a held Shift the event does not report is left to the browser", shiftKey = False, held = True, pressed = False, expect = leftToTheBrowser }
                            , { name = "Shift tapped, then an Enter without it, is left to the browser", shiftKey = False, held = False, pressed = True, expect = leftToTheBrowser }
                            , { name = "Shift tapped, then an Enter with it, is left to the browser", shiftKey = True, held = False, pressed = True, expect = leftToTheBrowser }
                            ]
                        )
                    , test "on a phone, Shift going down sends onPress and stops, so Elm redraws before a fast Enter" <|
                        \_ ->
                            textBox.draw (onAPhone { pressed = False, held = False })
                                |> Event.simulate (keydown "Shift" True)
                                |> Expect.all [ Event.expect ShiftPressedMsg, Event.expectStopPropagation ]
                    , test "on a phone, Shift coming up sends onRelease and stops, so Elm redraws before a fast Enter" <|
                        \_ ->
                            textBox.draw (onAPhone { pressed = True, held = True })
                                |> Event.simulate (keyup "Shift" False)
                                |> Expect.all [ Event.expect ShiftReleasedMsg, Event.expectStopPropagation ]
                    , describe "what the box sends of the Shift key and of other keys"
                        (List.map
                            (\row ->
                                test row.name <|
                                    \_ ->
                                        textBox.draw row.shift
                                            |> Event.simulate row.event
                                            |> Event.toResult
                                            |> Result.toMaybe
                                            |> Expect.equal row.want
                            )
                            [ { name = "on a phone, the box losing focus with Shift held sends onRelease", shift = onAPhone { pressed = True, held = True }, event = focusout, want = Just ShiftReleasedMsg }
                            , { name = "on a phone, the box losing focus with Shift not held sends nothing", shift = onAPhone { pressed = True, held = False }, event = focusout, want = Nothing }
                            , { name = "on a phone, a letter going down sends nothing", shift = onAPhone { pressed = False, held = False }, event = keydown "a" False, want = Nothing }
                            , { name = "on a phone, a letter coming up sends nothing", shift = onAPhone { pressed = False, held = False }, event = keyup "a" False, want = Nothing }
                            , { name = "on a computer, Shift going down sends nothing", shift = Nothing, event = keydown "Shift" True, want = Nothing }
                            , { name = "on a computer, Shift coming up sends nothing", shift = Nothing, event = keyup "Shift" False, want = Nothing }
                            , { name = "on a computer, a letter coming up sends nothing", shift = Nothing, event = keyup "a" False, want = Nothing }
                            ]
                        )
                    ]
            )
            textBoxes
        )


{-| The two text boxes, each drawn with what it is told of the Shift key, and the
message its Enter saves with.
-}
textBoxes : List { name : String, save : Msg, draw : Maybe (Controls.ShiftKey Msg) -> Query.Single Msg }
textBoxes =
    [ { name = "the answer field"
      , save = EnteredMsg
      , draw =
            \shift ->
                let
                    config : CardView.CardConfig Msg
                    config =
                        ViewFixtures.cardConfig OtherMsg
                in
                CardView.card { config | position = 2, card = Fixtures.cardWithDetail, answer = Open, onEnter = EnteredMsg, shift = shift }
                    |> Query.fromHtml
                    |> Query.find [ tag "textarea" ]
      }
    , { name = "the report box"
      , save = SentMsg
      , draw =
            \shift ->
                ViewFixtures.reportBoxWith
                    { onType = \_ -> OtherMsg
                    , onFiles = \_ -> OtherMsg
                    , onDragOver = OtherMsg
                    , onSubmit = SentMsg
                    , onCancel = OtherMsg
                    }
                    []
                    ""
                    shift
                    |> Query.find [ id "report-text" ]
      }
    ]


onAPhone : { pressed : Bool, held : Bool } -> Maybe (Controls.ShiftKey Msg)
onAPhone key =
    Just { pressed = key.pressed, held = key.held, onPress = ShiftPressedMsg, onRelease = ShiftReleasedMsg }


savesWithNoNewLine : Msg -> Event.Event Msg -> Expect.Expectation
savesWithNoNewLine save =
    Expect.all [ Event.expect save, Event.expectPreventDefault ]


leftToTheBrowser : Msg -> Event.Event Msg -> Expect.Expectation
leftToTheBrowser _ =
    Event.toResult >> Result.toMaybe >> Expect.equal Nothing


keyup : String -> Bool -> ( String, Encode.Value )
keyup k shift =
    Event.custom "keyup"
        (Encode.object [ ( "key", Encode.string k ), ( "shiftKey", Encode.bool shift ) ])


focusout : ( String, Encode.Value )
focusout =
    Event.custom "focusout" (Encode.object [])
