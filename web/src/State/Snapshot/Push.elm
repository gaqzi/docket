module State.Snapshot.Push exposing (Found, Subscription, encodeFound, encodeSubscription, foundDecoder, subscriptionDecoder, withoutKeys)

{-| What the shell knows of the browser's web push.
-}

import Json.Decode as Decode exposing (Decoder)
import Json.Encode as Encode


{-| The browser's push subscription: its address and its two keys.
-}
type alias Subscription =
    { endpoint : String
    , p256dh : String
    , auth : String
    }


{-| Whether notifications are refused for docket in this browser, and the
endpoint of the subscription it holds.
-}
type alias Found =
    { blocked : Bool
    , endpoint : Maybe String
    }


{-| Written as the browser's subscription.toJSON() writes it.
-}
encodeSubscription : Subscription -> Encode.Value
encodeSubscription subscription =
    Encode.object
        [ ( "endpoint", Encode.string subscription.endpoint )
        , ( "keys", Encode.object [ ( "p256dh", Encode.string subscription.p256dh ), ( "auth", Encode.string subscription.auth ) ] )
        ]


subscriptionDecoder : Decoder Subscription
subscriptionDecoder =
    Decode.map3 Subscription
        (Decode.field "endpoint" Decode.string)
        (Decode.at [ "keys", "p256dh" ] Decode.string)
        (Decode.at [ "keys", "auth" ] Decode.string)


{-| The subscription as a report may keep it: its keys blank.
-}
withoutKeys : Subscription -> Subscription
withoutKeys subscription =
    { subscription | p256dh = "", auth = "" }


encodeFound : Found -> Encode.Value
encodeFound found =
    Encode.object
        [ ( "blocked", Encode.bool found.blocked )
        , ( "subscription"
          , Maybe.map (\endpoint -> Encode.object [ ( "endpoint", Encode.string endpoint ) ]) found.endpoint
                |> Maybe.withDefault Encode.null
          )
        ]


foundDecoder : Decoder Found
foundDecoder =
    Decode.map2 Found
        (Decode.field "blocked" Decode.bool)
        (Decode.field "subscription" (Decode.nullable (Decode.field "endpoint" Decode.string)))
