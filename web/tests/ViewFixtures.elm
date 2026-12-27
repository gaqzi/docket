module ViewFixtures exposing (cardConfig, stackConfig)

{-| What a card and a stack are drawn from where a test says nothing else: an
open card and an empty, inactive stack, whose every handler gives the message
it is passed.
-}

import Fixtures
import Json.Decode as Decode
import Piece exposing (Activity(..), Answer(..), Place(..))


cardConfig : msg -> Piece.CardConfig msg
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
    , onToggle = \_ _ -> msg
    , onFocus = msg
    , onChip = msg
    , onFieldFocus = msg
    , onFieldBlur = msg
    , onPress = Decode.succeed msg
    , earlier = { content = Piece.EarlierShort, onPress = msg }
    , above = ""
    , shift = Nothing
    , optionKeys = [ "a", "b" ]
    , typed = ""
    , prefixes = []
    , onBead = \_ -> msg
    , onBeadHover = \_ _ -> msg
    , onBeadLeave = msg
    , project = "/work/p"
    , onFile = \_ _ -> msg
    }


stackConfig : msg -> Piece.StackConfig msg
stackConfig msg =
    { session = "session-a"
    , activity = Inactive
    , sources = []
    , answered = 0
    , total = 0
    , sending = Nothing
    , refused = Nothing
    , onSend = msg
    , prefixes = []
    , onBead = \_ -> msg
    , onBeadHover = \_ _ -> msg
    , onBeadLeave = msg
    , onToggleBriefing = \_ _ -> msg
    , project = "/work/p"
    , onFile = \_ _ -> msg
    , waiting = Nothing
    , waitingOpen = False
    , onToggleWaiting = \_ -> msg
    }
