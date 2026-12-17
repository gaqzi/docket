module Board exposing (Board, Card, Session, Status(..), decoder)

import Json.Decode as Decode exposing (Decoder)


type alias Board =
    { seq : Int
    , sessions : List Session
    }


type alias Session =
    { session : String
    , project : String
    , cards : List Card
    }


type alias Card =
    { id : String
    , source : String
    , question : String
    , options : List String
    , status : Status
    , answer : String
    }


type Status
    = Open
    | Answered
    | Sent


decoder : Decoder Board
decoder =
    Decode.map2 Board
        (Decode.field "seq" Decode.int)
        (Decode.field "sessions" (Decode.list sessionDecoder))


sessionDecoder : Decoder Session
sessionDecoder =
    Decode.map3 Session
        (Decode.field "session" Decode.string)
        (Decode.field "project" Decode.string)
        (Decode.field "cards" (Decode.list cardDecoder))


cardDecoder : Decoder Card
cardDecoder =
    Decode.map6 Card
        (Decode.field "id" Decode.string)
        (Decode.field "source" Decode.string)
        (Decode.field "question" Decode.string)
        (Decode.field "options" (Decode.list Decode.string))
        (Decode.field "status" statusDecoder)
        (Decode.field "answer" Decode.string)


statusDecoder : Decoder Status
statusDecoder =
    Decode.string
        |> Decode.andThen
            (\s ->
                case s of
                    "open" ->
                        Decode.succeed Open

                    "answered" ->
                        Decode.succeed Answered

                    "sent" ->
                        Decode.succeed Sent

                    _ ->
                        Decode.fail ("unknown card status " ++ s)
            )
