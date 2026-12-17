module Board exposing (Board, Card, Detail, Session, Status(..), decoder)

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
    , blocks : String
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
    }


type Status
    = Open
    | Later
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
    Decode.succeed Card
        |> andMap (Decode.field "id" Decode.string)
        |> andMap (Decode.field "source" Decode.string)
        |> andMap (Decode.field "blocks" Decode.string)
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
    Decode.map2 Detail
        (Decode.field "title" Decode.string)
        (Decode.field "body" Decode.string)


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

                    _ ->
                        Decode.fail ("unknown card status " ++ s)
            )
