module ViewFixtures exposing (Mods, ReportBoxHears, cardConfig, keycapLabelled, keycapPiece, keydown, keydownWith, links, noMods, reportBoxWith, stackConfig)

{-| What a card and a stack are drawn from where a test says nothing else: an
open card and an empty, inactive stack, whose every handler gives the message
it is passed. Beside them stand the helpers that several of the drawing tests
use.
-}

import Fixtures
import Html
import Json.Decode as Decode
import Json.Encode as Encode
import Kit.Controls as Controls
import Kit.RichView as RichView
import Reports.Reporter as Reporter
import State.Changes.UnsentReports as UnsentReports
import Test.Html.Event as Event
import Test.Html.Query as Query
import Test.Html.Selector exposing (exactText)
import TestQuery exposing (dataPiece)
import Threads.CardView as CardView exposing (Answer(..), Place(..))
import Threads.StackView as StackView exposing (Activity(..))


cardConfig : msg -> CardView.CardConfig msg
cardConfig msg =
    { position = 1
    , card = Fixtures.card
    , answer = Open
    , place = NoPlace
    , details = \_ -> False
    , optionDetails = Nothing
    , onPick = \_ -> msg
    , onPark = msg
    , onType = \_ -> msg
    , onUse = msg
    , onEnter = msg
    , onButtonDown = msg
    , onToggle = \_ _ -> msg
    , onFocus = msg
    , onTypedAnswer = msg
    , onFieldFocus = msg
    , onFieldBlur = msg
    , onPress = Decode.succeed msg
    , earlier = { content = CardView.EarlierShort, onPress = msg }
    , above = ""
    , shift = Nothing
    , optionKeys = [ "a", "b" ]
    , typed = ""
    , links = links msg
    }


stackConfig : msg -> StackView.StackConfig msg
stackConfig msg =
    { session = "session-a"
    , activity = Inactive
    , sources = []
    , answered = 0
    , total = 0
    , sending = Nothing
    , refused = Nothing
    , onSend = msg
    , links = links msg
    , onToggleBriefing = \_ _ -> msg
    , waiting = Nothing
    , waitingOpen = False
    , onToggleWaiting = \_ -> msg
    }


{-| The links of that card and that stack.
-}
links : msg -> RichView.Links msg
links msg =
    { prefixes = []
    , onBead = \_ -> msg
    , onBeadHover = \_ _ -> msg
    , onBeadLeave = msg
    , project = "/work/p"
    , onFile = \_ _ -> msg
    , linkFiles = True
    }


{-| The messages a report box sends.
-}
type alias ReportBoxHears msg =
    { onType : String -> msg
    , onFiles : List UnsentReports.Attachment -> msg
    , onDragOver : msg
    , onSubmit : msg
    , onCancel : msg
    }


reportBoxWith : ReportBoxHears msg -> List String -> String -> Maybe (Controls.ShiftKey msg) -> Query.Single msg
reportBoxWith hears files text_ shift =
    Reporter.reportBox
        { text = text_
        , files = files
        , unsent = Html.text ""
        , onType = hears.onType
        , onFiles = hears.onFiles
        , onDragOver = hears.onDragOver
        , onSubmit = hears.onSubmit
        , onCancel = hears.onCancel
        , shift = shift
        }
        |> Query.fromHtml


keycapPiece : Test.Html.Selector.Selector
keycapPiece =
    dataPiece "keycap"


keycapLabelled : String -> Test.Html.Selector.Selector
keycapLabelled label =
    Test.Html.Selector.all [ dataPiece "keycap", exactText label ]


type alias Mods =
    { shift : Bool, ctrl : Bool, alt : Bool, meta : Bool }


noMods : Mods
noMods =
    { shift = False, ctrl = False, alt = False, meta = False }


keydownWith : String -> Mods -> ( String, Encode.Value )
keydownWith k mods =
    Event.custom "keydown"
        (Encode.object
            [ ( "key", Encode.string k )
            , ( "shiftKey", Encode.bool mods.shift )
            , ( "ctrlKey", Encode.bool mods.ctrl )
            , ( "altKey", Encode.bool mods.alt )
            , ( "metaKey", Encode.bool mods.meta )
            ]
        )


keydown : String -> Bool -> ( String, Encode.Value )
keydown k shift =
    Event.custom "keydown"
        (Encode.object [ ( "key", Encode.string k ), ( "shiftKey", Encode.bool shift ) ])
