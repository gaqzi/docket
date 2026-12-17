module Api exposing (Request, answerRequest, boardRequest, sendRequest)

import Json.Encode as Encode


type alias Request =
    { method : String
    , url : String
    , headers : List ( String, String )
    , body : Maybe Encode.Value
    }


answerRequest : String -> String -> String -> Request
answerRequest page card answer =
    { method = "POST"
    , url = "/api/cards/" ++ card ++ "/answer"
    , headers = pageHeaders page
    , body = Just (Encode.object [ ( "answer", Encode.string answer ) ])
    }


sendRequest : String -> String -> Request
sendRequest page session =
    { method = "POST"
    , url = "/api/sessions/" ++ session ++ "/send"
    , headers = pageHeaders page
    , body = Nothing
    }


boardRequest : String -> Request
boardRequest page =
    { method = "GET"
    , url = "/api/board"
    , headers = pageHeaders page
    , body = Nothing
    }


pageHeaders : String -> List ( String, String )
pageHeaders page =
    [ ( "Docket-Page", page ) ]
