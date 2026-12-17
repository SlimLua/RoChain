local gui=script.Parent
-- Dedicated menu, without movement controls over the mobile buttons.
task.spawn(function()
    local module=game:GetService("Players").LocalPlayer.PlayerScripts:WaitForChild("PlayerModule",5)
    if module then require(module):GetControls():Disable() end
end)
local remote=game:GetService("ReplicatedStorage"):WaitForChild("Exchange")
local input=game:GetService("UserInputService")
local nav=game:GetService("GuiService")
local function color(hex)return Color3.fromHex(hex)end
local ink,base,card,mint,white,muted="0E1823","142432","1E3447","71F3C3","F4FAFF","B3CAD8"
local function box(parent,kind,bg,h)
    local o=Instance.new(kind)
    o.Size=UDim2.new(1,0,0,h)
    o.BorderSizePixel=0
    o.BackgroundColor3=color(bg or ink)
    o.BackgroundTransparency=if bg then 0 else 1
    if bg then Instance.new("UICorner",o).CornerRadius=UDim.new(0,10) end
    o.Parent=parent
    return o
end
local function label(p,t,size,fg,x,w)
    local o=box(p,"TextLabel",nil,0)
    o.Size=UDim2.new(w or 1,-12,1,0)
    o.Position=UDim2.new(x or 0,8,0,0)
    o.Text=t
    o.Font=Enum.Font.GothamMedium
    o.TextSize=size
    o.TextColor3=color(fg or white)
    o.TextXAlignment=Enum.TextXAlignment.Left
    o.TextWrapped=true
    return o
end
local function button(p,t,fn,bg)
    local b=box(p,"TextButton",bg or card,44)
    b.Text=t;b.TextSize=14;b.Font=Enum.Font.GothamBold
    b.TextColor3=color(if bg==mint then ink else white)
    b.Activated:Connect(fn)
    return b
end
local shell=box(gui,"Frame",ink,0)
shell.Size=UDim2.fromScale(.95,.94)
shell.AnchorPoint=Vector2.new(.5,.5)
shell.Position=UDim2.fromScale(.5,.5)
Instance.new("UISizeConstraint",shell).MaxSize=Vector2.new(720,610)
local function strip(y,h)
    local row=box(shell,"Frame",nil,h)
    row.Size=UDim2.new(1,-28,0,h);row.Position=UDim2.fromOffset(14,y)
    return row
end
local header=strip(5,42)
label(header,"ROCHAIN",21,mint,0,.52).Font=Enum.Font.GothamBold
local wallet=label(header,"",15,white,.52,.48)
wallet.TextXAlignment=Enum.TextXAlignment.Right
local tabs=strip(49,40)
local sc=box(shell,"ScrollingFrame",nil,0)
sc.Size=UDim2.new(1,-28,1,-142);sc.Position=UDim2.fromOffset(14,98)
sc.CanvasSize=UDim2.new();sc.AutomaticCanvasSize=Enum.AutomaticSize.Y
sc.ScrollBarThickness=3;sc.ScrollBarImageColor3=color(mint)
local layout=Instance.new("UIListLayout",sc)
layout.Padding=UDim.new(0,8);layout.SortOrder=Enum.SortOrder.LayoutOrder
local footer=strip(0,40);footer.Position=UDim2.new(0,14,1,-42)
local note=label(footer,"Connecting…",12,muted,0,.71)
local busy,offline=false,true
local data={offers={},activity={},inventory={}}
local tab,filter,cheap="Browse","",false
local render,refresh
local function invoke(...)
    if busy then return nil end
    busy=true;note.Text="Pending…"
    local start=os.clock()
    local ok,r=pcall(remote.InvokeServer,remote,...)
    busy=false
    print("RoChain UI",select(1,...),math.floor((os.clock()-start)*1000),"ms")
    if not ok or r.status=="read only" or r.status=="pending" or r.status=="error" then
        offline=true
        note.Text=if ok and r.status=="pending" then "Pending · refresh to recover" else "Read only · retry refresh"
        return nil
    end
    note.Text=r.code or r.status or "Ready"
    return r
end
local function clear()
    for _,o in sc:GetChildren() do if o~=layout then o:Destroy() end end
    sc.CanvasPosition=Vector2.zero
end
local function line(t,fg,h)
    return label(box(sc,"Frame",nil,h or 34),t,14,fg or muted)
end
local function entry(placeholder,initial)
    local b=box(sc,"TextBox",base,44)
    b.Font=Enum.Font.GothamMedium;b.TextSize=15;b.TextColor3=color(white)
    b.PlaceholderText=placeholder;b.PlaceholderColor3=color(muted)
    b.Text=initial;b.ClearTextOnFocus=false
    return b
end
local function focus(b)
    if input.GamepadEnabled then nav.SelectedObject=b end
end
local function confirm(o,r)
    if not r or not r.ticket then return end
    clear()
    line("COLLECTIBLE PASSPORT",mint)
    line(o.definition.."   /   #"..o.serial.."   ·   "..(o.trait or "v1"),white,42).TextSize=20
    line("Supply issued  "..(o.supply or "—").."     ·     "..(if data.demo then "Simulated custody" else "Authority record"),muted,42)
    local last=r.history and r.history[#r.history]
    line(if last then "Last recorded sale  "..last.price.." COIN · identities hidden" else "No prior sale shown · identities hidden")
    line("Total  "..r.price.."     ·     Fee  "..r.fee.."     ·     Seller receives  "..(tonumber(r.price)-r.fee),white,48)
    line(if r.action=="place" then "Listing lasts 1 hour" else "Quote valid for up to 30 seconds")
    local used=false
    local back=button(sc,"Back",function() if not busy then render() end end)
    button(sc,"Confirm "..r.action,function()
        if busy or used or offline then return end
        used=true
        local result=invoke("confirm",r.ticket)
        if result then refresh(false,result.code or result.status) end
    end,mint)
    focus(back)
end
local function selectItem(o)
    if offline or busy then return end
    if tab=="Browse" then confirm(o,invoke("select",o.order));return end
    clear();line("LIST  /  "..o.definition.."   #"..o.serial,mint)
    local price=entry("Price in COIN","")
    local review=button(sc,"Review listing",function()confirm(o,invoke("list",o.item,price.Text))end,mint)
    button(sc,"Back",function()render()end)
    focus(review)
end
local tabButtons={}
render=function()
    clear()
    for name,b in tabButtons do
        b.BackgroundColor3=color(if tab==name then mint else base)
        b.TextColor3=color(if tab==name then ink else muted)
    end
    wallet.Text=(data.balance or "—").."   COIN"
    if tab=="Browse" then
        local search=entry("Search collectibles",filter)
        local row=box(sc,"Frame",nil,42)
        local b=button(row,"Search",function()filter=search.Text;refresh(false)end)
        b.Size=UDim2.new(.48,0,1,0)
        local c=button(row,if cheap then "Under 500  ✓" else "Under 500",function()cheap=not cheap;render()end)
        c.Position=UDim2.fromScale(.51,0);c.Size=UDim2.new(.49,0,1,0)
        if shell.AbsoluteSize.Y<450 then
            search.Parent=row
            search.Size=UDim2.fromScale(.43,1)
            search.PlaceholderText="Search"
            b.Position=UDim2.fromScale(.45,0);b.Size=UDim2.fromScale(.23,1)
            c.Position=UDim2.fromScale(.7,0);c.Size=UDim2.fromScale(.3,1)
            c.Text=if cheap then "< 500  ✓" else "< 500"
            header.TextLabel.Text=if data.demo then "ROCHAIN  /  SIM" else "ROCHAIN"
        else
            line("EXACT SERIALS    /    "..(if data.demo then "STUDIO SIMULATION" else "EXCHANGE"),mint)
        end
    elseif tab=="Bag" then line("INVENTORY    /    Choose an item to list",mint)
    else line("ACTIVITY    /    Settled events",mint) end
    local count=0
    if tab=="Activity" then
        for _,row in data.activity do line(row.direction.."   ·   "..row.item.."   /   "..row.price.." COIN",white,46);count+=1 end
    else
        for i,o in (if tab=="Browse" then data.offers else data.inventory) do
            if tab=="Browse" and (o.side~="exact" or (cheap and tonumber(o.price)>=500)) then continue end
            count+=1
            local b=button(sc,"",function()selectItem(o)end,base)
            b.Size=UDim2.new(1,-5,0,72)
            local badge=box(b,"Frame",({"77D6FA","C6A3FF","FFC677"})[(i-1)%3+1],22)
            badge.Size=UDim2.fromOffset(22,22);badge.Position=UDim2.new(0,16,.5,-11);badge.Rotation=45
            local caption=label(b,o.definition.."\n#"..o.serial,15,white,0,.65)
            caption.Position=UDim2.fromOffset(52,0);caption.Size=UDim2.new(.66,-54,1,0)
            label(b,if tab=="Bag" then "List  +" elseif o.mine=="true" then "Cancel" else o.price.." COIN",14,mint,.66,.34)
        end
    end
    if count==0 then line("Nothing here yet.") end
    if data.more and tab=="Browse" then button(sc,"Next page",function()refresh(true)end) end
    focus(tabButtons[tab])
end
refresh=function(nextPage,message)
    local r=invoke("load",if nextPage then "next" else "first",filter)
    if not r or not r.offers then return end
    data=r;offline=false;render()
    note.Text=(message or "Updated").."  ·  "..os.date("!%H:%M:%S",tonumber(data.stamp)).." UTC"
end
local sections={"Browse","Bag","Activity"}
input.InputBegan:Connect(function(key,processed)
    if processed or busy or input:GetFocusedTextBox() then return end
    local step=if key.KeyCode==Enum.KeyCode.ButtonR1 then 1 elseif key.KeyCode==Enum.KeyCode.ButtonL1 then -1 else 0
    if step~=0 then
        tab=sections[((table.find(sections,tab)-1+step)%#sections)+1]
        render()
    end
end)
for i,name in sections do
    local b=button(tabs,name,function()if not busy then tab=name;render()end end)
    b.Position=UDim2.fromScale((i-1)/3,0);b.Size=UDim2.new(1/3,-4,1,0)
    b.Name=name
    tabButtons[name]=b
end
tabButtons.Browse.NextSelectionRight=tabButtons.Bag
tabButtons.Bag.NextSelectionRight=tabButtons.Activity
tabButtons.Activity.NextSelectionLeft=tabButtons.Bag
tabButtons.Bag.NextSelectionLeft=tabButtons.Browse
local reload=button(footer,"Refresh",function()refresh(false)end)
reload.Position=UDim2.fromScale(.71,0);reload.Size=UDim2.fromScale(.29,.9)
refresh(false)
