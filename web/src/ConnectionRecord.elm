module ConnectionRecord exposing (Outcome(..))

{-| How a check of the board that did not reach docket failed.
-}


type Outcome
    = Timeout
    | NetworkError
    | ServerError
