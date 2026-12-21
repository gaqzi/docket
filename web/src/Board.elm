module Board exposing (Board, Card, Detail, Session, Status(..), Unit, blockedOnOwner, decoder, encode)

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


type alias Board =
    { seq : Int
    , prefixes : List String
    , units : List Unit
    , sessions : List Session
    }


type alias Unit =
    { unit : String
    , project : String
    , title : String
    , standing : String
    , step : String
    , waitingOn : String
    , until : String
    , why : String
    , stopped : Bool
    , branch : String
    , land : String
    , leftovers : List String
    , session : String
    , sessionName : String
    }


{-| A live unit that is blocked and waiting on the owner.
-}
blockedOnOwner : Unit -> Bool
blockedOnOwner u =
    not u.stopped && u.standing == "blocked" && u.waitingOn == "human"


type alias Session =
    { session : String
    , project : String
    , cards : List Card
    }


type alias Card =
    { id : String
    , source : String
    , briefing : String
    , question : String
    , options : List String
    , recommendation : String
    , why : String
    , details : List Detail
    , status : Status
    , answer : String
    }


type alias Detail =
    { title : String
    , body : String
    , option : Maybe String
    }


type Status
    = Open
    | Later
    | Answered
    | Sent
    | Withdrawn


decoder : Decoder Board
decoder =
    Decode.map4 Board
        (Decode.field "seq" Decode.int)
        (Decode.oneOf
            [ Decode.field "prefixes" (Decode.list Decode.string)
            , Decode.succeed [] -- a board saved before prefixes existed
            ]
        )
        (Decode.oneOf
            [ Decode.field "units" (Decode.list unitDecoder)
            , Decode.succeed [] -- a board saved before units existed
            ]
        )
        (Decode.field "sessions" (Decode.list sessionDecoder))


unitDecoder : Decoder Unit
unitDecoder =
    Decode.map7 (\withStopped stopped branch land leftovers session sessionName -> withStopped stopped branch land leftovers session sessionName)
        unitFieldsDecoder
        (Decode.oneOf [ Decode.field "stopped" Decode.bool, Decode.succeed False ])
        (optionalString "branch")
        (optionalString "land")
        (Decode.oneOf [ Decode.field "leftovers" (Decode.list Decode.string), Decode.succeed [] ])
        (optionalString "session")
        (optionalString "sessionName")


unitFieldsDecoder : Decoder (Bool -> String -> String -> List String -> String -> String -> Unit)
unitFieldsDecoder =
    Decode.map8 Unit
        (Decode.field "unit" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "title" Decode.string)
        (Decode.field "standing" Decode.string)
        (Decode.field "step" Decode.string)
        (optionalString "waitingOn")
        (optionalString "until")
        (optionalString "why")


optionalString : String -> Decoder String
optionalString name =
    Decode.oneOf [ Decode.field name Decode.string, Decode.succeed "" ]


sessionDecoder : Decoder Session
sessionDecoder =
    Decode.map3 Session
        (Decode.field "session" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "cards" (Decode.list cardDecoder))


cardDecoder : Decoder Card
cardDecoder =
    Decode.succeed Card
        |> andMap (Decode.field "id" Decode.string)
        |> andMap (Decode.field "source" Decode.string)
        |> andMap (Decode.oneOf [ Decode.field "briefing" Decode.string, Decode.field "blocks" Decode.string ])
        |> andMap (Decode.field "question" Decode.string)
        |> andMap (Decode.field "options" (Decode.list Decode.string))
        |> andMap (Decode.field "recommendation" Decode.string)
        |> andMap (Decode.field "why" Decode.string)
        |> andMap (Decode.field "details" (Decode.list detailDecoder))
        |> andMap (Decode.field "status" statusDecoder)
        |> andMap (Decode.field "answer" Decode.string)


andMap : Decoder a -> Decoder (a -> b) -> Decoder b
andMap =
    Decode.map2 (|>)


detailDecoder : Decoder Detail
detailDecoder =
    Decode.map3 Detail
        (Decode.field "title" Decode.string)
        (Decode.field "body" Decode.string)
        (Decode.maybe (Decode.field "option" Decode.string))


statusDecoder : Decoder Status
statusDecoder =
    Decode.string
        |> Decode.andThen
            (\s ->
                case s of
                    "open" ->
                        Decode.succeed Open

                    "later" ->
                        Decode.succeed Later

                    "answered" ->
                        Decode.succeed Answered

                    "sent" ->
                        Decode.succeed Sent

                    "withdrawn" ->
                        Decode.succeed Withdrawn

                    _ ->
                        Decode.fail ("unknown card status " ++ s)
            )


{-| The JSON the server serves for the board; the inverse of decoder.
-}
encode : Board -> Encode.Value
encode board =
    Encode.object
        [ ( "seq", Encode.int board.seq )
        , ( "prefixes", Encode.list Encode.string board.prefixes )
        , ( "sessions", Encode.list encodeSession board.sessions )
        , ( "units", Encode.list encodeUnit board.units )
        ]


encodeUnit : Unit -> Encode.Value
encodeUnit unit =
    Encode.object
        [ ( "unit", Encode.string unit.unit )
        , ( "project", Encode.string unit.project )
        , ( "title", Encode.string unit.title )
        , ( "standing", Encode.string unit.standing )
        , ( "step", Encode.string unit.step )
        , ( "waitingOn", Encode.string unit.waitingOn )
        , ( "until", Encode.string unit.until )
        , ( "why", Encode.string unit.why )
        , ( "stopped", Encode.bool unit.stopped )
        , ( "branch", Encode.string unit.branch )
        , ( "land", Encode.string unit.land )
        , ( "leftovers", Encode.list Encode.string unit.leftovers )
        , ( "session", Encode.string unit.session )
        , ( "sessionName", Encode.string unit.sessionName )
        ]


encodeSession : Session -> Encode.Value
encodeSession session =
    Encode.object
        [ ( "session", Encode.string session.session )
        , ( "project", Encode.string session.project )
        , ( "cards", Encode.list encodeCard session.cards )
        ]


encodeCard : Card -> Encode.Value
encodeCard card =
    Encode.object
        [ ( "id", Encode.string card.id )
        , ( "source", Encode.string card.source )
        , ( "briefing", Encode.string card.briefing )
        , ( "question", Encode.string card.question )
        , ( "options", Encode.list Encode.string card.options )
        , ( "recommendation", Encode.string card.recommendation )
        , ( "why", Encode.string card.why )
        , ( "details", Encode.list encodeDetail card.details )
        , ( "status", Encode.string (statusName card.status) )
        , ( "answer", Encode.string card.answer )
        ]


encodeDetail : Detail -> Encode.Value
encodeDetail detail =
    Encode.object
        ([ ( "title", Encode.string detail.title )
         , ( "body", Encode.string detail.body )
         ]
            ++ (detail.option |> Maybe.map (\o -> [ ( "option", Encode.string o ) ]) |> Maybe.withDefault [])
        )


statusName : Status -> String
statusName status =
    case status of
        Open ->
            "open"

        Later ->
            "later"

        Answered ->
            "answered"

        Sent ->
            "sent"

        Withdrawn ->
            "withdrawn"
