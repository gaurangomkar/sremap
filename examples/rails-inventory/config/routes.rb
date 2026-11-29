Rails.application.routes.draw do
  get "up" => "rails/health#show", as: :rails_health_check

  namespace :api do
    resources :items, only: [:index, :show, :update] do
      post "reserve", to: "items#reserve"
    end
    get "stock/:sku", to: "stock#show"
  end
end
